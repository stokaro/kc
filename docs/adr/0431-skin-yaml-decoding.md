# 0431. tui/skin decodes skin files with go.yaml.in/yaml/v3

- Status: Proposed
- Date: 2026-11-29
- Issue: #431
- Answers: open question 1 of [0431](0431-tui-module.md) (skin decoding)

## Context

Step 3 of [0431](0431-tui-module.md) moves the generic part of
`internal/ui/skin` into `tui/skin`. kc decoded skin files with
`sigs.k8s.io/yaml`'s `UnmarshalStrict`, which tui must not import. 0431
chose `go.yaml.in/yaml/v3` with unknown keys refused, and left open
whether its errors read differently. The criterion it set: the skin error
tests keep checking the field names and that all errors are reported. If
yaml/v3 could not keep them, kc would decode the YAML and tui would take
only the decoded struct.

The tests check four things: a bad color names its field (`panel.frame`,
`panel.title.foreground`) and its value, every bad color is reported, an
unknown key is named, and a bad skin falls back to the default palette.
The color checks come from `File.Palette`, after decoding, so the decoder
does not touch them. Only the unknown key goes through the decoder.

Both decoders were run on the same inputs (go.yaml.in/yaml/v3 v3.0.6 with
`KnownFields(true)`, sigs.k8s.io/yaml v1.6.0):

| Input | sigs.k8s.io/yaml | yaml/v3 |
| --- | --- | --- |
| One unknown key | `json: unknown field "backgroud"` | `line 2: field backgroud not found in type skin.PanelColors` |
| Three unknown keys | the first only | each one, with its line |
| A mapping where a string belongs, or the reverse | `cannot unmarshal string into Go struct field .panel.cursor` | `` line 2: cannot unmarshal !!str `red` into skin.ColorPair `` |
| A key given twice, bad syntax | an error with the line | an error with the line |
| Empty file, comments only, `null` | no error | `io.EOF` for the first two, which Parse treats as an empty skin |
| `Background:` (upper case) | accepted: encoding/json matches keys without case | refused as an unknown key |
| `0x10`, `010` | converted by YAML 1.1 to `16` and `8` | kept as written: `0x10` is a bad color, `010` is ANSI 10 |
| `yes` | converted to `true`, a bad color | kept as `yes`, a bad color |
| `196`, `#f80` in quotes, anchors | the same | the same |

## Decision

1. `tui/skin` decodes with `go.yaml.in/yaml/v3` and `KnownFields(true)`.
   It meets the criterion: the unknown key is named, and every unknown key
   is reported rather than only the first. The moved tests pass unchanged,
   and new tests check that three unknown keys are each reported with
   their line, that a wrong type names its line, and that an empty file is
   the default skin. kc keeps no YAML code for skins.
2. Parse turns the decoder's list of errors into one error per line
   (`errors.Join`), so kc's startup toast, which joins lines with "; ",
   reads `skin …/bad.yaml: parse skin: line 2: field backgroud not found
   in type skin.PanelColors; line 3: …`. The color errors were already
   joined that way.
3. `File` keeps its `json` tags next to the new `yaml` tags, so a program
   can still embed it in a configuration it decodes with JSON rules.
4. The context frame colors become `skin.Rules`. `Rules.Add` checks one
   rule and returns its problem without a position; kc adds
   `contexts[i]:` to each error, so its messages read as before
   (`contexts[3]: color "pink": …`). kc keeps the conversion from
   `appconfig.ContextColorConfig` and `~/.kc/skins` in
   `internal/ui/app_skin.go`; `internal/ui/skin` is gone.

## Alternatives considered

- **kc decodes, tui takes the struct.** No difference in behavior at
  all, but every program that wants skin files would write the decoding
  itself, `Load` would need a decode callback, and kc would keep a
  sigs.k8s.io/yaml call for one struct. 0431 kept it for the case that
  yaml/v3 failed the criterion, and it does not.
- **A case-insensitive key match on top of yaml/v3**, to accept
  `Background:` as before. The documented keys and the built-in skins are
  lower case, encoding/json's folding was a side effect of the JSON
  conversion, and the custom matching would be code to keep for a form
  nobody was told to write.
- **Rewriting yaml/v3's messages** ("unknown key backgroud" instead of
  "field backgroud not found in type skin.PanelColors"). It would depend
  on the wording of another library's errors. The line number, which
  sigs.k8s.io/yaml did not give, matters more.

## Consequences

- A skin file that used upper-case keys, or wrote a color number in hex
  or with a leading zero, loaded before and now shows an error at startup
  (or, for `010`, another color), and kc uses `mc`. Neither form was
  documented; `docs/configuration.md` now says keys are lower case.
- tui requires `go.yaml.in/yaml/v3` v3.0.6, the version kc already has as
  an indirect requirement, so tui's minimum stays at kc's.
- Errors name the line of each problem, and all unknown keys show at once
  instead of one per restart.
