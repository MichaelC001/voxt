package main

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hehehai/VoxtMini/internal/i18n"
	"github.com/hehehai/VoxtMini/internal/providers"
	"github.com/hehehai/VoxtMini/internal/settings"
	"github.com/hehehai/VoxtMini/internal/uitext"
)

// providerDialog is the open service dialog's form.
type providerDialog struct {
	preset             *providers.Preset // nil when closed; a fresh copy identifies each opening
	name, key          string
	endpoint, appID    string
	model, customModel string // model: the select's label
	enabled            bool
	// The advanced parameters, as typed ("" the default).
	advanced                 bool // the section is open
	prompt, language         string
	hints                    bool
	temp, topP, maxTok, body string
	err, errMore             string // a save or check error
	saving, removeKey        bool
	test                     *providerTest
	fam                      dialogFamily // the family's keys (family_keys.go)
	// A language model's API ("" its usual one, llm.APIResponses) and web
	// search while rewriting.
	api    string
	search bool
}

// otherModel is the model select's last choice: a model id typed in.
func otherModel() string { return i18n.T("Other model") }

// ---- The dialog ----

func (a *app) openProviderDialog(kind providers.Kind, id string) {
	pr, ok := providers.LookupPreset(kind, id)
	if !ok {
		return
	}
	p, exists := providers.Setup(a.prefs, kind, id)
	d := providerDialog{preset: &pr, enabled: !exists || p.Enabled,
		name: p.Name, endpoint: p.Endpoint, appID: p.AppID, prompt: p.Prompt, language: p.Language, hints: !p.NoHints,
		maxTok: intText(p.MaxTokens), temp: floatText(p.Temperature), topP: floatText(p.TopP), body: p.ExtraBody,
		api: p.API, search: p.WebSearch}
	d.model = cmp.Or(p.Model, pr.Model)
	if d.model == "" || !slices.Contains(pr.Models, d.model) {
		d.model, d.customModel = otherModel(), d.model
	}
	d.advanced = d.prompt != "" || d.language != "" || !d.hints || d.temp != "" || d.topP != "" || d.maxTok != "" || d.body != "" ||
		d.api != "" || d.search
	acc := providers.Account(kind, id)
	// A new key is shared with the family by default (spec §8.3); a key
	// of its own saved before only when asked.
	d.fam = dialogFamily{ref: p.CredentialRef, share: p.CredentialRef != "" || !a.hasKey(acc)}
	a.rmDlg = d
	a.loadDialogFamily()
	if _, read := a.keyMask(acc); !read {
		a.loadRemoteKeys([]string{acc})
	}
	a.bump()
}

func intText(n int) string {
	if n <= 0 {
		return ""
	}
	return strconv.Itoa(n)
}

func floatText(v *float64) string {
	if v == nil {
		return ""
	}
	return strconv.FormatFloat(*v, 'f', -1, 64)
}

// setup is the setup the dialog's form describes, or what is wrong with
// its advanced parameters ("" when they are fine).
func (d *providerDialog) setup() (settings.Provider, string) {
	pr := d.preset
	p := settings.Provider{ID: pr.ID, Enabled: d.enabled, Endpoint: strings.TrimSpace(d.endpoint), AppID: strings.TrimSpace(d.appID)}
	if pr.Custom {
		p.Name = strings.TrimSpace(d.name)
	}
	model := d.model
	if model == otherModel() {
		model = strings.TrimSpace(d.customModel)
	}
	if model != pr.Model {
		p.Model = model
	}
	if pr.Kind == providers.ASR {
		p.Prompt, p.Language, p.NoHints = strings.TrimSpace(d.prompt), d.language, !d.hints
		if !pr.Prompt {
			p.Prompt = ""
		}
		return p, ""
	}
	var ok bool
	if p.Temperature, ok = modelNumber(d.temp, 0, 2); !ok {
		return p, i18n.T("Temperature is a number from 0 to 2.")
	}
	if p.TopP, ok = modelNumber(d.topP, 0, 1); !ok {
		return p, i18n.T("Top-p is a number from 0 to 1.")
	}
	if s := strings.TrimSpace(d.maxTok); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 16 || n > 200000 {
			return p, i18n.T("Max output tokens is a whole number from 16 to 200000.")
		}
		p.MaxTokens = n
	}
	p.ExtraBody = strings.TrimSpace(d.body)
	if pr.Responses {
		p.API = d.api
	}
	p.WebSearch = d.search && providers.SearchSupported(p)
	if _, err := providers.ExtraBody(p.ExtraBody); err != nil {
		return p, i18n.T("The extra body must be a JSON object, like {\"thinking\": {\"type\": \"disabled\"}}.")
	}
	return p, ""
}

// checkedSetup validates the form for both Test and Save. A test can
// also try a disabled service and reports endpoint errors by its button.
func (a *app) checkedSetup(test bool) (settings.Provider, bool) {
	d := &a.rmDlg
	p, bad := d.setup()
	d.err, d.errMore = bad, ""
	if test {
		d.test, p.Enabled = nil, true
	}
	if bad == "" {
		err := providers.CheckEndpoint(d.preset.Kind, p)
		if err == nil {
			return p, true
		}
		if test {
			d.test = &providerTest{res: &providers.TestResult{Err: err, At: time.Now()}}
		} else {
			d.err, d.errMore = uitext.ProviderErrorText(err)
		}
	}
	a.bump()
	return p, false
}

func (a *app) testDialog() {
	if p, ok := a.checkedSetup(true); ok {
		a.testProvider(a.rmDlg.preset.Kind, p, &a.rmDlg)
	}
}

// saveProviderDialog saves the key (when typed or removed), then the
// setup. A later dialog, even for the same service, keeps its own draft.
func (a *app) saveProviderDialog() {
	p, ok := a.checkedSetup(false)
	if !ok {
		return
	}
	d := &a.rmDlg
	pr, fam := d.preset, d.fam
	name := uitext.ProviderName(pr.Kind, p)
	plan := a.dialogKeyPlan(p, "VoxtMini "+name)
	prior := a.rmTests[plan.acc]
	d.saving = true
	a.bump()
	a.async(func() {
		ref, err := plan.run()
		p.CredentialRef = ref
		a.post(func() {
			if err == nil {
				if a.rmTests[plan.acc] == prior {
					delete(a.rmTests, plan.acc)
				}
				a.updateSettings(func(s *settings.Settings) { providers.Put(s, pr.Kind, p) })
				if d.preset == pr {
					*d = providerDialog{}
				}
				a.toast(i18n.T("%s saved", name))
			} else if d.preset == pr {
				d.saving = false
				d.err, d.errMore = i18n.T("Could not save the key in the Keychain."), err.Error()
			} else {
				a.dialogClosed(fam)
			}
			a.loadRemoteKeys([]string{plan.acc}) // what the Keychain holds now
		})
	})
}
