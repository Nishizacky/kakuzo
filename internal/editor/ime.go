package editor

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"kz/internal/config"
	"kz/internal/term"
	"kz/internal/ui"
)

// Built-in Japanese input mode. It implements a small SKK-style romaji -> kana
// -> kanji conversion with an optional external SKK-JISYO dictionary. No OS IME
// API, CGO, or third-party package is involved, so it works on a bare TTY.

const maxIMECandidates = 12

var romajiTable = map[string]string{
	// Three-character digraphs.
	"kya": "きゃ", "kyu": "きゅ", "kyo": "きょ",
	"sha": "しゃ", "shu": "しゅ", "sho": "しょ",
	"cha": "ちゃ", "chu": "ちゅ", "cho": "ちょ",
	"nya": "にゃ", "nyu": "にゅ", "nyo": "にょ",
	"hya": "ひゃ", "hyu": "ひゅ", "hyo": "ひょ",
	"mya": "みゃ", "myu": "みゅ", "myo": "みょ",
	"rya": "りゃ", "ryu": "りゅ", "ryo": "りょ",
	"gya": "ぎゃ", "gyu": "ぎゅ", "gyo": "ぎょ",
	"ja": "じゃ", "ju": "じゅ", "jo": "じょ",
	"bya": "びゃ", "byu": "びゅ", "byo": "びょ",
	"pya": "ぴゃ", "pyu": "ぴゅ", "pyo": "ぴょ",
	// Two-character syllables.
	"ka": "か", "ki": "き", "ku": "く", "ke": "け", "ko": "こ",
	"sa": "さ", "si": "し", "shi": "し", "su": "す", "se": "せ", "so": "そ",
	"ta": "た", "ti": "ち", "chi": "ち", "tu": "つ", "tsu": "つ", "te": "て", "to": "と",
	"na": "な", "ni": "に", "nu": "ぬ", "ne": "ね", "no": "の",
	"ha": "は", "hi": "ひ", "hu": "ふ", "fu": "ふ", "he": "へ", "ho": "ほ",
	"ma": "ま", "mi": "み", "mu": "む", "me": "め", "mo": "も",
	"ya": "や", "yu": "ゆ", "yo": "よ",
	"ra": "ら", "ri": "り", "ru": "る", "re": "れ", "ro": "ろ",
	"wa": "わ", "wi": "ゐ", "we": "ゑ", "wo": "を",
	"ga": "が", "gi": "ぎ", "gu": "ぐ", "ge": "げ", "go": "ご",
	"za": "ざ", "zi": "じ", "ji": "じ", "zu": "ず", "ze": "ぜ", "zo": "ぞ",
	"da": "だ", "di": "ぢ", "du": "づ", "de": "で", "do": "ど",
	"ba": "ば", "bi": "び", "bu": "ぶ", "be": "べ", "bo": "ぼ",
	"pa": "ぱ", "pi": "ぴ", "pu": "ぷ", "pe": "ぺ", "po": "ぽ",
	"fa": "ふぁ", "fi": "ふぃ", "fe": "ふぇ", "fo": "ふぉ",
	"a": "あ", "i": "い", "u": "う", "e": "え", "o": "お",
	"n": "ん",
}

// Built-in starter dictionary. A full SKK dictionary can be dropped into
// ~/.config/kz/SKK-JISYO (or $XDG_CONFIG_HOME/kz/SKK-JISYO).
var builtinIMEDict = map[string][]string{
	"あい":    {"愛", "合い", "相"},
	"あさ":    {"朝", "浅"},
	"あたらしい": {"新しい"},
	"いりょう":  {"医療"},
	"いんぷっと": {"入力"},
	"うごく":   {"動く"},
	"えき":    {"駅", "液", "益"},
	"おおきい":  {"大きい"},
	"おわり":   {"終わり", "終り"},
	"かんじ":   {"漢字", "感じ", "換字"},
	"かんすう":  {"関数"},
	"きかん":   {"期間", "機関", "気管"},
	"きょう":   {"今日", "強", "鏡"},
	"くうかん":  {"空間"},
	"けいしき":  {"形式", "公式"},
	"こまんど":  {"コマンド"},
	"さくせい":  {"作成"},
	"さがす":   {"探す", "検索"},
	"しゃしん":  {"写真"},
	"しゅうへん": {"周辺"},
	"じかん":   {"時間"},
	"じっそう":  {"実装"},
	"すうじ":   {"数字"},
	"せってい":  {"設定"},
	"せいぎょ":  {"制御"},
	"せんたく":  {"選択"},
	"そうさ":   {"操作", "検索"},
	"たいしょう": {"対象", "対照"},
	"ちず":    {"地図"},
	"てすと":   {"テスト"},
	"でーた":   {"データ"},
	"とじる":   {"閉じる"},
	"ないよう":  {"内容"},
	"なっとう":  {"納豆"},
	"にほん":   {"日本"},
	"にほんご":  {"日本語"},
	"にんしき":  {"認識"},
	"はつおん":  {"発音"},
	"はんてい":  {"判定"},
	"ひらがな":  {"平仮名"},
	"ふぁいる":  {"ファイル"},
	"ぶんしょう": {"文章"},
	"へんしゅう": {"編集", "変種"},
	"ほぞん":   {"保存"},
	"ほうほう":  {"方法"},
	"めいれい":  {"命令"},
	"もじ":    {"文字"},
	"やめる":   {"止める", "辞める"},
	"ゆうこう":  {"有効", "効力"},
	"ようこそ":  {"ようこそ", "歓迎"},
	"りょうり":  {"料理"},
	"れきし":   {"歴史"},
	"わたし":   {"私"},
	"ん":     {"ん"},
}

func romajiToKana(s string) string {
	s = strings.ToLower(s)
	var b strings.Builder
	for i := 0; i < len(s); {
		rest := s[i:]
		// Doubled consonant (except n/l) becomes a small tsu.
		if i+1 < len(s) && s[i] == s[i+1] && s[i] != 'n' && s[i] != 'l' &&
			strings.ContainsRune("bcdfghjkmnpqrstvwxyz", rune(s[i])) {
			b.WriteRune('っ')
			i++
			continue
		}
		matched := false
		for _, n := range []int{3, 2, 1} {
			if len(rest) < n {
				continue
			}
			kana, ok := romajiTable[rest[:n]]
			if !ok {
				continue
			}
			// A lone "n" becomes ん only when no following vowel/y/n starts a syllable.
			if n == 1 && rest[0] == 'n' && len(rest) > 1 && strings.ContainsRune("aiueoyn", rune(rest[1])) {
				continue
			}
			b.WriteString(kana)
			i += n
			matched = true
			break
		}
		if !matched {
			r, size := utf8.DecodeRuneInString(rest)
			b.WriteRune(r)
			i += size
		}
	}
	return b.String()
}

// imeLoadJISYO merges the optional SKK-JISYO file into the dictionary once.
// Lines use the standard "kana /cand1;cand2;/" syntax (";;" comments ignored).
func (e *Editor) imeLoadJISYO() {
	if e.imeDict != nil {
		return
	}
	dict := make(map[string][]string, len(builtinIMEDict))
	for k, v := range builtinIMEDict {
		dict[k] = append([]string(nil), v...)
	}
	path := filepath.Join(filepath.Dir(config.TOMLPath()), "SKK-JISYO")
	data, err := os.ReadFile(path)
	if err == nil {
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, ";;") {
				continue
			}
			parts := strings.SplitN(line, "/", 3)
			if len(parts) < 3 {
				continue
			}
			key := strings.TrimSpace(parts[0])
			if key == "" {
				continue
			}
			for _, c := range strings.Split(parts[1], ";") {
				c = strings.TrimSpace(c)
				if c != "" {
					dict[key] = append(dict[key], c)
				}
			}
		}
	}
	e.imeDict = dict
}

func (e *Editor) imeUpdateCandidates() {
	e.imeLoadJISYO()
	kana := romajiToKana(e.imeInput)
	var out []string
	seen := map[string]bool{}
	add := func(s string) {
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	for _, c := range e.imeDict[kana] {
		add(c)
	}
	add(kana)
	if e.imeInput != "" && kana != e.imeInput {
		add(e.imeInput)
	}
	if kana != "" {
		keys := make([]string, 0, len(e.imeDict))
		for k := range e.imeDict {
			if k != kana && strings.HasPrefix(k, kana) {
				keys = append(keys, k)
			}
		}
		sort.Strings(keys)
		for _, k := range keys {
			for _, c := range e.imeDict[k] {
				add(c)
				if len(out) >= maxIMECandidates {
					break
				}
			}
			if len(out) >= maxIMECandidates {
				break
			}
		}
	}
	if len(out) > maxIMECandidates {
		out = out[:maxIMECandidates]
	}
	e.imeCandidates = out
	if e.imeCandSel >= len(out) {
		e.imeCandSel = 0
	}
	if e.imeCandSel < 0 {
		e.imeCandSel = 0
	}
}

func (e *Editor) imeSelected() string {
	if e.imeCandSel < 0 || e.imeCandSel >= len(e.imeCandidates) {
		return ""
	}
	return e.imeCandidates[e.imeCandSel]
}

// imeDeactivate clears transient IME state without changing e.mode.
func (e *Editor) imeDeactivate() {
	e.imeActive = false
	e.imeInput = ""
	e.imeCandidates = nil
	e.imeCandSel = 0
}

func (e *Editor) openIME() {
	if e.mode == ModeIME || e.imeActive {
		return
	}
	e.imeLoadJISYO()
	e.imePrevMode = e.mode
	e.imeActive = true
	e.imeInput = ""
	e.imeCandSel = 0
	e.setMode(ModeIME)
	e.imeUpdateCandidates()
}

func (e *Editor) toggleIME() {
	if e.imeActive || e.mode == ModeIME {
		e.imeQuit()
		return
	}
	e.openIME()
}

func (e *Editor) closeIME() {
	if !e.imeActive && e.mode != ModeIME {
		return
	}
	prev := e.imePrevMode
	if prev == ModeIME {
		prev = ModeNormal
	}
	e.imeDeactivate()
	e.setMode(prev)
	e.setMessage("IME closed")
}

func (e *Editor) imeCommit() {
	text := e.imeSelected()
	if text != "" {
		e.insertText(text)
		e.setMessage("IME inserted: " + text)
	}
}

// imeInsert commits the selected candidate and keeps the IME panel open.
func (e *Editor) imeInsert() {
	if !e.imeActive {
		return
	}
	e.imeCommit()
	e.imeInput = ""
	e.imeCandSel = 0
	e.imeUpdateCandidates()
}

// imeQuit closes the panel without inserting anything.
func (e *Editor) imeQuit() {
	e.closeIME()
}

// imeInsertQuit commits the selected candidate and closes the panel.
func (e *Editor) imeInsertQuit() {
	if !e.imeActive {
		return
	}
	e.imeCommit()
	e.closeIME()
}

func (e *Editor) imeNextCandidate() {
	if len(e.imeCandidates) == 0 {
		return
	}
	e.imeCandSel = (e.imeCandSel + 1) % len(e.imeCandidates)
}

func (e *Editor) imePrevCandidate() {
	if len(e.imeCandidates) == 0 {
		return
	}
	e.imeCandSel = (e.imeCandSel - 1 + len(e.imeCandidates)) % len(e.imeCandidates)
}

func (e *Editor) handleIMEKey(k term.Key) {
	if e.recording && !e.playing {
		e.macroBuf = append(e.macroBuf, k)
	}
	if e.handleBinding(ModeIME, k) {
		return
	}
	switch {
	case k.Type == term.KeyEsc:
		e.imeQuit()
	case k.Type == term.KeyEnter:
		e.imeInsert()
	case k.IsCtrl('o'):
		e.imeInsertQuit()
	case k.Type == term.KeyTab && k.Mod&term.ModShift != 0,
		k.Type == term.KeyUp, k.IsCtrl('p'):
		e.imePrevCandidate()
	case k.Type == term.KeyTab, k.Type == term.KeyDown, k.IsCtrl('n'):
		e.imeNextCandidate()
	case k.Type == term.KeyBackspace:
		e.imeInput = trimLastRune(e.imeInput)
		e.imeCandSel = 0
		e.imeUpdateCandidates()
	case k.Type == term.KeyRune && k.Mod == term.ModNone:
		e.imeInput += string(k.Rune)
		e.imeCandSel = 0
		e.imeUpdateCandidates()
	}
}

// applyIMEView lays out the main buffer on top and splits the lower half into
// a left buffer preview (with the candidate inserted at the cursor) and a
// right candidate window.
func (e *Editor) applyIMEView(v *ui.View, size term.Size) {
	contentH := visibleHeight(size)
	upperH := contentH / 2
	lowerH := contentH - upperH
	if upperH < 1 {
		upperH = 1
	}
	if lowerH < 1 {
		lowerH = 1
	}
	leftW := size.Cols / 2
	rightW := size.Cols - leftW
	cand := e.imeSelected()

	main := e.sels.Main()
	line, col := e.buf.LineCol(main.Head)
	if line < e.scroll {
		e.scroll = line
	}
	if line >= e.scroll+upperH {
		e.scroll = line - upperH + 1
	}
	upper := e.paneFor(&Window{buf: e.buf, sels: e.sels, scroll: e.scroll},
		ui.Rect{X: 0, Y: 0, W: size.Cols, H: upperH}, e.cfg.Highlight)
	upper.Active = false

	startLine := max(0, line-lowerH+1)
	insPos := main.Head - e.buf.LineStart(line)
	if insPos < 0 {
		insPos = 0
	}
	if insPos > len(e.buf.LineContent(line)) {
		insPos = len(e.buf.LineContent(line))
	}
	previewLines := make([]string, 0, lowerH)
	for i := 0; i < lowerH; i++ {
		abs := startLine + i
		if abs >= e.buf.LineCount() {
			break
		}
		txt := e.buf.LineContent(abs)
		if abs == line {
			txt = txt[:insPos] + cand + txt[insPos:]
		}
		previewLines = append(previewLines, txt)
	}
	previewSel := []ui.Range{}
	if cand != "" {
		previewSel = append(previewSel, ui.Range{Start: insPos, End: insPos + len(cand)})
	}
	caretPos := insPos + len(cand)
	previewSel = append(previewSel, ui.Range{Start: caretPos, End: caretPos, Head: caretPos, Main: true})
	preview := ui.Pane{
		Rect:        ui.Rect{X: 0, Y: upperH, W: leftW, H: lowerH},
		Lines:       previewLines,
		TopLine:     startLine,
		TotalLines:  e.buf.LineCount(),
		Selections:  previewSel,
		Path:        "IME PREVIEW",
		CurrentLine: line,
		Active:      true,
		Cursor:      ui.CursorBar,
	}

	candLines := make([]string, 0, len(e.imeCandidates))
	for i, c := range e.imeCandidates {
		marker := "  "
		if i == e.imeCandSel {
			marker = "> "
		}
		candLines = append(candLines, fmt.Sprintf("%s%d. %s", marker, i+1, c))
	}
	var candSel []ui.Range
	if e.imeCandSel >= 0 && e.imeCandSel < len(candLines) {
		off := 0
		for i := 0; i < e.imeCandSel; i++ {
			off += len(candLines[i])
		}
		candSel = []ui.Range{{Start: off, End: off + len(candLines[e.imeCandSel])}}
	}
	candidates := ui.Pane{
		Rect:       ui.Rect{X: leftW, Y: upperH, W: rightW, H: lowerH},
		Lines:      candLines,
		TopLine:    0,
		TotalLines: len(candLines),
		Selections: candSel,
		Path:       "IME CANDIDATES",
		Active:     false,
		Cursor:     ui.CursorBlock,
	}

	v.Lines = nil
	v.LineOffsets = nil
	v.Selections = nil
	v.Completion = nil
	v.Panes = []ui.Pane{upper, preview, candidates}
	v.CurrentLine = line
	v.CurrentCol = col
	v.Prompt = "IME " + e.imeInput
	v.Message = "Enter insert | Esc quit | C-o insert+quit | Tab/C-n next | C-p prev"
	v.Path += " [IME]"
}
