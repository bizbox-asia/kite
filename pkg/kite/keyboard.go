package kite

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// KeyOptions tunes PressWith/KeyDownWith/KeyUpWith.
type KeyOptions struct {
	// Modifiers holds Alt, Control, Meta and/or Shift keys held for this key.
	Modifiers []string
	// Text overrides the text inserted by a keyDown event.
	Text string
	// Delay pauses between dispatched key events.
	Delay time.Duration
}

type keyDef struct {
	key  string
	code string
	vk   int
	text string
}

var keyDefs = map[string]keyDef{
	"Enter":      {"Enter", "Enter", 13, "\r"},
	"Tab":        {"Tab", "Tab", 9, ""},
	"Escape":     {"Escape", "Escape", 27, ""},
	"Backspace":  {"Backspace", "Backspace", 8, ""},
	"Delete":     {"Delete", "Delete", 46, ""},
	"Insert":     {"Insert", "Insert", 45, ""},
	"ArrowLeft":  {"ArrowLeft", "ArrowLeft", 37, ""},
	"ArrowUp":    {"ArrowUp", "ArrowUp", 38, ""},
	"ArrowRight": {"ArrowRight", "ArrowRight", 39, ""},
	"ArrowDown":  {"ArrowDown", "ArrowDown", 40, ""},
	"Home":       {"Home", "Home", 36, ""},
	"End":        {"End", "End", 35, ""},
	"PageUp":     {"PageUp", "PageUp", 33, ""},
	"PageDown":   {"PageDown", "PageDown", 34, ""},
	"Space":      {" ", "Space", 32, " "},
	"Shift":      {"Shift", "ShiftLeft", 16, ""},
	"Control":    {"Control", "ControlLeft", 17, ""},
	"Alt":        {"Alt", "AltLeft", 18, ""},
	"Meta":       {"Meta", "MetaLeft", 91, ""},
	"CapsLock":   {"CapsLock", "CapsLock", 20, ""},
	"F1":         {"F1", "F1", 112, ""},
	"F2":         {"F2", "F2", 113, ""},
	"F3":         {"F3", "F3", 114, ""},
	"F4":         {"F4", "F4", 115, ""},
	"F5":         {"F5", "F5", 116, ""},
	"F6":         {"F6", "F6", 117, ""},
	"F7":         {"F7", "F7", 118, ""},
	"F8":         {"F8", "F8", 119, ""},
	"F9":         {"F9", "F9", 120, ""},
	"F10":        {"F10", "F10", 121, ""},
	"F11":        {"F11", "F11", 122, ""},
	"F12":        {"F12", "F12", 123, ""},
}

var keyAliases = map[string]string{
	"esc":     "Escape",
	"return":  "Enter",
	"ctrl":    "Control",
	"cmd":     "Meta",
	"command": "Meta",
	"up":      "ArrowUp",
	"down":    "ArrowDown",
	"left":    "ArrowLeft",
	"right":   "ArrowRight",
}

var keyByName = func() map[string]string {
	m := make(map[string]string, len(keyDefs))
	for name := range keyDefs {
		m[strings.ToLower(name)] = name
	}
	return m
}()

// canonicalModifier normalizes a modifier name and reports whether it is one
// of the four supported modifiers.
func canonicalModifier(name string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "alt":
		return "Alt", true
	case "control", "ctrl":
		return "Control", true
	case "meta", "cmd", "command":
		return "Meta", true
	case "shift":
		return "Shift", true
	}
	return "", false
}

func modifierBit(name string) int {
	mod, ok := canonicalModifier(name)
	if !ok {
		return 0
	}
	return modifiersMask([]string{mod})
}

// Press sends a key. A single character without held modifiers is inserted as
// text; named keys (Enter, Tab, ArrowLeft, ...) and chords
// ("Control+Shift+R") are dispatched as key events.
func (p *Page) Press(ctx context.Context, key string) error {
	if len([]rune(key)) == 1 && !strings.Contains(key, "+") && !p.hasHeldModifiers() {
		p.opMu.Lock()
		defer p.opMu.Unlock()
		if err := p.b.conn.Call(ctx, p.SessionID, "Input.insertText", map[string]any{"text": key}, nil); err != nil {
			return err
		}
		p.invalidateCache()
		return nil
	}
	return p.PressWith(ctx, key, KeyOptions{})
}

// PressWith sends a key with options or a chord such as "Control+Shift+R".
func (p *Page) PressWith(ctx context.Context, key string, opts KeyOptions) error {
	p.opMu.Lock()
	defer p.opMu.Unlock()
	var err error
	if len([]rune(key)) == 1 && !strings.Contains(key, "+") && len(opts.Modifiers) == 0 &&
		opts.Text == "" && !p.hasHeldModifiers() {
		err = p.b.conn.Call(ctx, p.SessionID, "Input.insertText", map[string]any{"text": key}, nil)
	} else {
		err = p.pressSequence(ctx, key, opts)
	}
	if err == nil {
		p.invalidateCache()
	}
	return err
}

func (p *Page) pressSequence(ctx context.Context, key string, opts KeyOptions) error {
	var mods []string
	var def keyDef
	var err error
	if strings.Contains(key, "+") {
		mods, def, err = parseChord(key)
		if err != nil {
			return err
		}
	} else {
		def, err = keyDefForE(key)
		if err != nil {
			return err
		}
	}
	for _, raw := range opts.Modifiers {
		mod, ok := canonicalModifier(raw)
		if !ok {
			return fmt.Errorf("unknown modifier %q", raw)
		}
		mods = appendUniqueModifier(mods, mod)
	}
	held := p.heldModifiersSnapshot()
	allMask := modifiersMask(held) | modifiersMask(mods)
	var transient []string
	for _, m := range mods {
		if !containsModifier(held, m) {
			transient = append(transient, m)
		}
	}
	dispatched := append([]string(nil), held...)
	var pressedTransient []string
	defer func() {
		if len(pressedTransient) == 0 {
			return
		}
		rCtx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		for i := len(pressedTransient) - 1; i >= 0; i-- {
			md, _ := keyDefForE(pressedTransient[i])
			_ = p.dispatchKey(rCtx, "keyUp", md, allMask, "")
		}
	}()
	for _, m := range transient {
		dispatched = appendUniqueModifier(dispatched, m)
		md, _ := keyDefForE(m)
		if err := p.dispatchKey(ctx, "keyDown", md, modifiersMask(dispatched), ""); err != nil {
			return err
		}
		pressedTransient = append(pressedTransient, m)
		if opts.Delay > 0 {
			if err := Sleep(ctx, opts.Delay); err != nil {
				return err
			}
		}
	}
	text := opts.Text
	if text == "" {
		text = def.text
		if allMask&(1|2|4) != 0 {
			text = "" // never type text for Ctrl/Alt/Meta chords
		}
	}
	if err := p.dispatchKey(ctx, "keyDown", def, allMask, text); err != nil {
		return err
	}
	if opts.Delay > 0 {
		if err := Sleep(ctx, opts.Delay); err != nil {
			return err
		}
	}
	if err := p.dispatchKey(ctx, "keyUp", def, allMask, ""); err != nil {
		return err
	}
	for i := len(pressedTransient) - 1; i >= 0; i-- {
		m := pressedTransient[i]
		md, _ := keyDefForE(m)
		if err := p.dispatchKey(ctx, "keyUp", md, allMask, ""); err != nil {
			return err
		}
		pressedTransient = pressedTransient[:i]
		if opts.Delay > 0 {
			if err := Sleep(ctx, opts.Delay); err != nil {
				return err
			}
		}
	}
	return nil
}

// KeyDown dispatches a keyDown event for a named key or one character.
func (p *Page) KeyDown(ctx context.Context, key string) error {
	return p.KeyDownWith(ctx, key, KeyOptions{})
}

// KeyDownWith dispatches a keyDown event with optional per-call modifiers.
func (p *Page) KeyDownWith(ctx context.Context, key string, opts KeyOptions) error {
	if p.closed.Load() {
		return ErrPageClosed
	}
	p.opMu.Lock()
	defer p.opMu.Unlock()
	def, err := keyDefForE(key)
	if err != nil {
		return err
	}
	mods, err := normalizeModifiers(opts.Modifiers)
	if err != nil {
		return err
	}
	held := p.heldModifiersSnapshot()
	allMask := modifiersMask(held) | modifiersMask(mods)
	var transient []string
	for _, m := range mods {
		if !containsModifier(held, m) {
			transient = append(transient, m)
		}
	}
	dispatched := append([]string(nil), held...)
	var pressedTransient []string
	defer func() {
		if len(pressedTransient) == 0 {
			return
		}
		rCtx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		for i := len(pressedTransient) - 1; i >= 0; i-- {
			md, _ := keyDefForE(pressedTransient[i])
			_ = p.dispatchKey(rCtx, "keyUp", md, allMask, "")
		}
	}()
	for _, m := range transient {
		dispatched = appendUniqueModifier(dispatched, m)
		md, _ := keyDefForE(m)
		if err := p.dispatchKey(ctx, "keyDown", md, modifiersMask(dispatched), ""); err != nil {
			return err
		}
		pressedTransient = append(pressedTransient, m)
	}
	text := opts.Text
	if text == "" {
		text = def.text
		if allMask&(1|2|4) != 0 {
			text = ""
		}
	}
	if err := p.dispatchKey(ctx, "keyDown", def, allMask, text); err != nil {
		return err
	}
	if isModifierName(key) {
		p.addHeldModifier(mustCanonicalModifier(key))
	}
	for i := len(pressedTransient) - 1; i >= 0; i-- {
		md, _ := keyDefForE(pressedTransient[i])
		if err := p.dispatchKey(ctx, "keyUp", md, allMask, ""); err != nil {
			return err
		}
		pressedTransient = pressedTransient[:i]
	}
	if opts.Delay > 0 {
		if err := Sleep(ctx, opts.Delay); err != nil {
			return err
		}
	}
	p.invalidateCache()
	return nil
}

// KeyUp dispatches a keyUp event for a named key or one character.
func (p *Page) KeyUp(ctx context.Context, key string) error {
	return p.KeyUpWith(ctx, key, KeyOptions{})
}

// KeyUpWith dispatches a keyUp event with optional modifiers.
func (p *Page) KeyUpWith(ctx context.Context, key string, opts KeyOptions) error {
	if p.closed.Load() {
		return ErrPageClosed
	}
	p.opMu.Lock()
	defer p.opMu.Unlock()
	def, err := keyDefForE(key)
	if err != nil {
		return err
	}
	mods, err := normalizeModifiers(opts.Modifiers)
	if err != nil {
		return err
	}
	held := p.heldModifiersSnapshot()
	allMask := modifiersMask(held) | modifiersMask(mods)
	if err := p.dispatchKey(ctx, "keyUp", def, allMask, ""); err != nil {
		return err
	}
	if isModifierName(key) {
		p.removeHeldModifier(mustCanonicalModifier(key))
	}
	if opts.Delay > 0 {
		if err := Sleep(ctx, opts.Delay); err != nil {
			return err
		}
	}
	p.invalidateCache()
	return nil
}

func (p *Page) dispatchKey(ctx context.Context, typ string, def keyDef, modifiers int, text string) error {
	params := map[string]any{
		"type":                  typ,
		"key":                   def.key,
		"code":                  def.code,
		"windowsVirtualKeyCode": def.vk,
		"nativeVirtualKeyCode":  def.vk,
	}
	if modifiers != 0 {
		params["modifiers"] = modifiers
	}
	if typ == "keyDown" && text != "" {
		params["text"] = text
	}
	return p.b.conn.Call(ctx, p.SessionID, "Input.dispatchKeyEvent", params, nil)
}

func normalizeModifiers(names []string) ([]string, error) {
	out := make([]string, 0, len(names))
	for _, raw := range names {
		mod, ok := canonicalModifier(raw)
		if !ok {
			return nil, fmt.Errorf("unknown modifier %q", raw)
		}
		out = appendUniqueModifier(out, mod)
	}
	return out, nil
}

func appendUniqueModifier(list []string, mod string) []string {
	for _, existing := range list {
		if existing == mod {
			return list
		}
	}
	return append(list, mod)
}

func containsModifier(list []string, mod string) bool {
	for _, existing := range list {
		if existing == mod {
			return true
		}
	}
	return false
}

func isModifierName(key string) bool {
	_, ok := canonicalModifier(key)
	return ok
}

func mustCanonicalModifier(key string) string {
	mod, _ := canonicalModifier(key)
	return mod
}

func (p *Page) heldModifiersSnapshot() []string {
	p.mu.RLock()
	defer p.mu.RUnlock()
	out := make([]string, 0, len(p.heldModifiers))
	for m := range p.heldModifiers {
		out = append(out, m)
	}
	return out
}

func (p *Page) hasHeldModifiers() bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return len(p.heldModifiers) > 0
}

func (p *Page) addHeldModifier(mod string) {
	p.mu.Lock()
	if p.heldModifiers == nil {
		p.heldModifiers = map[string]bool{}
	}
	p.heldModifiers[mod] = true
	p.mu.Unlock()
}

func (p *Page) removeHeldModifier(mod string) {
	p.mu.Lock()
	delete(p.heldModifiers, mod)
	p.mu.Unlock()
}

func keyDefForE(key string) (keyDef, error) {
	def, ok := keyDefFor(key)
	if !ok {
		return keyDef{}, fmt.Errorf("unknown key %q", key)
	}
	return def, nil
}

// parseChord parses "Modifier+...+Key" into canonical modifier names and the
// final key definition. Modifiers are deduplicated in first-seen order.
func parseChord(chord string) ([]string, keyDef, error) {
	parts := strings.Split(chord, "+")
	if len(parts) == 0 {
		return nil, keyDef{}, fmt.Errorf("invalid chord %q", chord)
	}
	keyPart := strings.TrimSpace(parts[len(parts)-1])
	if keyPart == "" {
		return nil, keyDef{}, fmt.Errorf("invalid chord %q: missing key", chord)
	}
	mods := make([]string, 0, len(parts)-1)
	for _, raw := range parts[:len(parts)-1] {
		name := strings.TrimSpace(raw)
		if name == "" {
			return nil, keyDef{}, fmt.Errorf("invalid chord %q: empty modifier", chord)
		}
		mod, ok := canonicalModifier(name)
		if !ok {
			return nil, keyDef{}, fmt.Errorf("unknown modifier %q", name)
		}
		mods = appendUniqueModifier(mods, mod)
	}
	def, ok := keyDefFor(keyPart)
	if !ok {
		return nil, keyDef{}, fmt.Errorf("unknown key %q", keyPart)
	}
	return mods, def, nil
}

// keyDefFor resolves a named key, or derives one for a single character.
func keyDefFor(key string) (keyDef, bool) {
	lower := strings.ToLower(strings.TrimSpace(key))
	if alias, ok := keyAliases[lower]; ok {
		lower = strings.ToLower(alias)
	}
	if canonical, ok := keyByName[lower]; ok {
		return keyDefs[canonical], true
	}
	rs := []rune(key)
	if len(rs) != 1 {
		return keyDef{}, false
	}
	r := rs[0]
	code := string(r)
	vk := int(r)
	if r >= 'a' && r <= 'z' {
		code = "Key" + strings.ToUpper(string(r))
		vk = int(r - 'a' + 'A')
	} else if r >= 'A' && r <= 'Z' {
		code = "Key" + string(r)
	}
	return keyDef{key: string(r), code: code, vk: vk, text: string(r)}, true
}
