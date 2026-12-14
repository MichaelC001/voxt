package mcp

// Recording session trigger and status tools (require Policy.AllowTrigger).

import "strings"

func triggerTools() []tool {
	tStatus := def("session_status", "Get current recording session state, active microphone, and latest result.", ScopeTrigger,
		func(c *call, _ struct{}) (any, error) {
			return c.srv.opt.Host.SessionStatus(c.ctx)
		})
	tStatus.readOnly = true

	return []tool{
		def("trigger_session", "Start, stop, toggle, or cancel a VoxtMini voice session, optionally selecting a microphone.", ScopeTrigger,
			func(c *call, in TriggerRequest) (any, error) {
				feat := strings.ToLower(strings.TrimSpace(in.Feature))
				if feat != "transcribe" && feat != "translate" && feat != "rewrite" {
					return nil, fail("bad_arguments", "feature must be transcribe, translate, or rewrite")
				}
				act := strings.ToLower(strings.TrimSpace(in.Action))
				if act != "start" && act != "stop" && act != "toggle" && act != "cancel" {
					return nil, fail("bad_arguments", "action must be start, stop, toggle, or cancel")
				}
				deliv := strings.ToLower(strings.TrimSpace(in.Deliver))
				if deliv != "" && deliv != "cursor" && deliv != "clipboard" && deliv != "card" {
					return nil, fail("bad_arguments", "deliver must be cursor, clipboard, or card")
				}
				lang := ""
				if strings.TrimSpace(in.TargetLanguage) != "" {
					var ok bool
					lang, ok = normalizeTargetLang(in.TargetLanguage)
					if !ok {
						return nil, fail("bad_arguments", "target_language must be en, zh, zh-Hans, or ja")
					}
				}
				if err := c.srv.gate.confirm(c, AskTrigger, "Trigger VoxtMini recording session ("+feat+" "+act+")", 1, false); err != nil {
					return nil, err
				}
				in.Feature = feat
				in.Action = act
				in.Device = strings.TrimSpace(in.Device)
				in.TargetLanguage = lang
				in.Deliver = deliv
				return c.srv.opt.Host.TriggerSession(c.ctx, in)
			}),

		tStatus,
	}
}
