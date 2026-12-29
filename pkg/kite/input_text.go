package kite

import (
	"context"
	"fmt"
	"math/rand/v2"
	"strings"
	"time"
)

// Fill focuses ref, selects its content and inserts value as text input.
// After inserting it verifies the field actually holds value; browsers ignore
// text insertion for some input types (time, date, number, ...), in which case
// the value is set through the native setter and input/change are dispatched.
func (p *Page) Fill(ctx context.Context, ref, value string, timeout ...time.Duration) error {
	return p.FillWith(ctx, ref, value, nil, timeout...)
}

// FillWith is Fill with optional per-call human overrides (human:true types the
// value keystroke by keystroke even when --human-input is off).
func (p *Page) FillWith(ctx context.Context, ref, value string, human *HumanOptions, timeout ...time.Duration) error {
	p.opMu.Lock()
	defer p.opMu.Unlock()
	if err := p.actionFocus(ctx, ref, true, firstTimeout(timeout)); err != nil {
		return err
	}
	resolved, err := p.b.resolveHuman(human)
	if err != nil {
		return err
	}
	if resolved.enabled {
		if err := p.humanType(ctx, value, resolved); err != nil {
			return err
		}
	} else if err := p.b.conn.Call(ctx, p.SessionID, "Input.insertText", map[string]any{"text": value}, nil); err != nil {
		return err
	}
	if err := p.verifyFill(ctx, ref, value); err != nil {
		return err
	}
	p.setCachedValue(ref, value)
	return nil
}

// verifyFill checks that value landed in the field. When the browser ignored
// the insertion (e.g. <input type=time>), it falls back to the native value
// setter plus input/change events so frameworks see a normal edit. Fields
// without a value property (contenteditable) are left alone.
func (p *Page) verifyFill(ctx context.Context, ref, want string) error {
	v, err := p.evalForRef(ctx, ref, `(ref, want) => {
		const el = window.__kite_refs && window.__kite_refs[ref];
		if (!el) return { ok: false, reason: 'missing' };
		if (!('value' in el) || el.value === undefined) {
			if (el.isContentEditable) {
				if ((el.innerText || '').trim() !== want.trim()) {
					el.innerText = want;
					el.dispatchEvent(new Event('input', { bubbles: true }));
				}
			}
			return { ok: true };
		}
		if (el.value === want) return { ok: true };
		try {
			const desc = Object.getOwnPropertyDescriptor(Object.getPrototypeOf(el), 'value');
			if (desc && desc.set) desc.set.call(el, want); else el.value = want;
		} catch (e) {
			return { ok: false, reason: String(e) };
		}
		if (el.value !== want) return { ok: false, reason: 'value stayed ' + JSON.stringify(el.value) };
		el.dispatchEvent(new Event('input', { bubbles: true }));
		el.dispatchEvent(new Event('change', { bubbles: true }));
		return { ok: true };
	}`, ref, want)
	if err != nil {
		return err
	}
	var res struct {
		OK     bool   `json:"ok"`
		Reason string `json:"reason"`
	}
	if err := v.Unmarshal(&res); err != nil {
		return err
	}
	if !res.OK {
		return fmt.Errorf("fill %s: %s", ref, res.Reason)
	}
	return nil
}

// Type focuses ref (when non-empty) and inserts text at the caret without replacing.
// It invalidates the snapshot/read cache because typing does not bump the
// page's mutation counter.
func (p *Page) Type(ctx context.Context, ref, text string, timeout ...time.Duration) error {
	return p.TypeWith(ctx, ref, text, nil, timeout...)
}

// TypeWith is Type with optional per-call human overrides (human:true types
// keystroke by keystroke even when --human-input is off).
func (p *Page) TypeWith(ctx context.Context, ref, text string, human *HumanOptions, timeout ...time.Duration) error {
	p.opMu.Lock()
	defer p.opMu.Unlock()
	if ref != "" {
		if err := p.actionFocus(ctx, ref, false, firstTimeout(timeout)); err != nil {
			return err
		}
	}
	resolved, err := p.b.resolveHuman(human)
	if err != nil {
		return err
	}
	if resolved.enabled {
		if err := p.humanType(ctx, text, resolved); err != nil {
			return err
		}
	} else if err := p.b.conn.Call(ctx, p.SessionID, "Input.insertText", map[string]any{"text": text}, nil); err != nil {
		return err
	}
	if ref != "" {
		p.mu.Lock()
		if idx, ok := p.cache[ref]; ok {
			cn := &p.cacheNodes[idx]
			if !cn.node.Sensitive || p.includeSensitive {
				cn.node.Value += text
				cn.valueLower = strings.ToLower(cn.node.Value)
			}
		}
		p.mu.Unlock()
	}
	p.invalidateCache()
	return nil
}

// humanType dispatches key events one character at a time using the human
// profile's cadence (variable delays, faster digraphs, longer pauses on
// spaces/punctuation) and, when typo_rate is set, occasionally types a nearby
// wrong key then corrects it with Backspace before typing the right character.
func (p *Page) humanType(ctx context.Context, text string, human resolvedHuman) error {
	var prev rune
	for _, r := range text {
		if human.typoRate > 0 && rand.Float64() < human.typoRate {
			if wrong, ok := humanTypoRune(r); ok {
				if err := p.humanTypeRune(ctx, wrong); err != nil {
					return err
				}
				pauseMs := human.spec.TypePauseMs * (0.5 + 0.5*rand.Float64())
				if pauseMs < 20 {
					pauseMs = 20
				}
				if err := Sleep(ctx, time.Duration(pauseMs*float64(time.Millisecond))); err != nil {
					return err
				}
				if err := p.humanBackspace(ctx); err != nil {
					return err
				}
				settleMs := human.spec.TypeMinMs * rand.Float64()
				if settleMs > 0 {
					if err := Sleep(ctx, time.Duration(settleMs*float64(time.Millisecond))); err != nil {
						return err
					}
				}
			}
		}
		if err := p.humanTypeRune(ctx, r); err != nil {
			return err
		}
		delayMs := humanTypingDelayMs(human.spec, prev, r, rand.Float64)
		if err := Sleep(ctx, time.Duration(delayMs*float64(time.Millisecond))); err != nil {
			return err
		}
		prev = r
	}
	return nil
}

func (p *Page) humanTypeRune(ctx context.Context, r rune) error {
	key, txt := string(r), string(r)
	if r == '\n' {
		key, txt = "Enter", "\r"
	}
	down := map[string]any{"type": "keyDown", "key": key, "text": txt, "unmodifiedText": txt}
	if def, err := keyDefForE(key); err == nil {
		down["code"] = def.code
		down["windowsVirtualKeyCode"] = def.vk
		down["nativeVirtualKeyCode"] = def.vk
	} else if r == '\n' {
		down["windowsVirtualKeyCode"] = 13
	}
	if err := p.b.conn.Call(ctx, p.SessionID, "Input.dispatchKeyEvent", down, nil); err != nil {
		return err
	}
	return p.b.conn.Call(ctx, p.SessionID, "Input.dispatchKeyEvent", map[string]any{"type": "keyUp", "key": key}, nil)
}

func (p *Page) humanBackspace(ctx context.Context) error {
	down := map[string]any{
		"type":                  "keyDown",
		"key":                   "Backspace",
		"code":                  "Backspace",
		"windowsVirtualKeyCode": 8,
		"nativeVirtualKeyCode":  8,
	}
	if err := p.b.conn.Call(ctx, p.SessionID, "Input.dispatchKeyEvent", down, nil); err != nil {
		return err
	}
	return p.b.conn.Call(ctx, p.SessionID, "Input.dispatchKeyEvent", map[string]any{
		"type":                  "keyUp",
		"key":                   "Backspace",
		"code":                  "Backspace",
		"windowsVirtualKeyCode": 8,
		"nativeVirtualKeyCode":  8,
	}, nil)
}

func (p *Page) focusRef(ctx context.Context, ref string, selectAll bool) (string, error) {
	v, err := p.evalForRef(ctx, ref, `(ref, selectAll) => {
		const el = window.__kite_refs && window.__kite_refs[ref];
		if (!el || !el.isConnected) return 'missing';
		if (el.disabled) return 'disabled';
		if (el.readOnly || el.getAttribute('readonly') !== null) return 'readonly';
		if (el.getAttribute('aria-disabled') === 'true') return 'aria-disabled';
		if (el.closest && el.closest('[inert]') !== null) return 'inert';
		if (el.checkVisibility && !el.checkVisibility({ checkOpacity: false, checkVisibilityCSS: true })) return 'hidden';
		el.focus();
		if (selectAll) {
			if (el.select) {
				el.select();
			} else if (el.isContentEditable) {
				const range = document.createRange();
				range.selectNodeContents(el);
				const sel = window.getSelection();
				if (sel) { sel.removeAllRanges(); sel.addRange(range); }
			}
		}
		return '';
	}`, ref, selectAll)
	if err != nil {
		return "", err
	}
	return v.String(), nil
}

// Clear focuses ref and clears its value, dispatching input/change events.
func (p *Page) Clear(ctx context.Context, ref string, timeout ...time.Duration) error {
	p.opMu.Lock()
	defer p.opMu.Unlock()
	if err := p.actionFocus(ctx, ref, true, firstTimeout(timeout)); err != nil {
		return err
	}
	if err := p.verifyFill(ctx, ref, ""); err != nil {
		return err
	}
	p.setCachedValue(ref, "")
	return nil
}

// Focus focuses ref without clicking or modifying its value.
func (p *Page) Focus(ctx context.Context, ref string) error {
	if err := p.checkRefGen(ref); err != nil {
		return err
	}
	v, err := p.evalForRef(ctx, ref, `(ref) => {
		const el = window.__kite_refs && window.__kite_refs[ref];
		if (!el) return false;
		el.focus();
		return true;
	}`, ref)
	if err != nil {
		return err
	}
	var ok bool
	if err := v.Unmarshal(&ok); err != nil {
		return err
	}
	if !ok {
		return ErrUnknownRef
	}
	return nil
}

// Blur removes focus from ref.
func (p *Page) Blur(ctx context.Context, ref string) error {
	if err := p.checkRefGen(ref); err != nil {
		return err
	}
	v, err := p.evalForRef(ctx, ref, `(ref) => {
		const el = window.__kite_refs && window.__kite_refs[ref];
		if (!el) return false;
		el.blur();
		return true;
	}`, ref)
	if err != nil {
		return err
	}
	var ok bool
	if err := v.Unmarshal(&ok); err != nil {
		return err
	}
	if !ok {
		return ErrUnknownRef
	}
	return nil
}
