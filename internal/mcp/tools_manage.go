package mcp

// Data management tools (require Policy.AllowManage + gate confirmation).

import (
	"context"
	"fmt"
	"strings"
)

const maxTermsBatch = 100

func manageTools() []tool {
	delTerm := def("delete_term", "Delete one dictionary term by id.", ScopeManage,
		func(c *call, in struct {
			ID string `json:"id" jsonschema:"Term id to delete"`
		}) (any, error) {
			return c.deleteOne(in.ID, "Delete dictionary term", false, c.srv.opt.Host.DeleteTerm)
		})
	delTerm.destructive = true

	delGroup := def("delete_app_group", "Delete one app enhancement group by id.", ScopeManage,
		func(c *call, in struct {
			ID string `json:"id" jsonschema:"App group id to delete"`
		}) (any, error) {
			return c.deleteOne(in.ID, "Delete app enhancement group", false, c.srv.opt.Host.DeleteAppGroup)
		})
	delGroup.destructive = true

	delHistory := def("delete_history", "Delete a single history entry (and its recording) by id.", ScopeManage,
		func(c *call, in struct {
			ID string `json:"id" jsonschema:"Single history entry id to delete"`
		}) (any, error) {
			// Deleting history always asks for explicit confirmation.
			return c.deleteOne(in.ID, "Delete one history entry", true, c.srv.opt.Host.DeleteHistory)
		})
	delHistory.destructive = true

	return []tool{
		def("upsert_terms", "Create or update one or more dictionary terms (batch up to 100).", ScopeManage,
			func(c *call, in struct {
				Terms []TermInput `json:"terms" jsonschema:"Terms to create or update (1-100)"`
			}) (any, error) {
				if len(in.Terms) == 0 {
					return nil, fail("bad_arguments", "terms must contain at least one item")
				}
				if len(in.Terms) > maxTermsBatch {
					return nil, fail("bad_arguments", fmt.Sprintf("at most %d terms per call", maxTermsBatch))
				}
				for i, tm := range in.Terms {
					if strings.TrimSpace(tm.Spelling) == "" {
						return nil, fail("bad_arguments", fmt.Sprintf("terms[%d].spelling is required", i))
					}
				}
				summary := fmt.Sprintf("Add or update %d dictionary term(s)", len(in.Terms))
				if err := c.srv.gate.confirm(c, AskManage, summary, len(in.Terms), len(in.Terms) > 20); err != nil {
					return nil, err
				}
				out, err := c.srv.opt.Host.UpsertTerms(c.ctx, in.Terms)
				return listResult(c, "terms", out, err)
			}),

		delTerm,

		def("upsert_category", "Create or rename a dictionary category.", ScopeManage,
			func(c *call, in CategoryInput) (any, error) {
				if strings.TrimSpace(in.Name) == "" {
					return nil, fail("bad_arguments", "name is required")
				}
				if err := c.srv.gate.confirm(c, AskManage, "Create or rename dictionary category", 1, false); err != nil {
					return nil, err
				}
				return c.srv.opt.Host.UpsertCategory(c.ctx, in)
			}),

		def("upsert_app_group", "Create or update an app enhancement group.", ScopeManage,
			func(c *call, in AppGroupInput) (any, error) {
				if strings.TrimSpace(in.Name) == "" {
					return nil, fail("bad_arguments", "name is required")
				}
				if err := c.srv.gate.confirm(c, AskManage, "Create or update app enhancement group", 1, false); err != nil {
					return nil, err
				}
				return c.srv.opt.Host.UpsertAppGroup(c.ctx, in)
			}),

		delGroup,
		delHistory,
	}
}

func (c *call) deleteOne(id, summary string, alwaysAsk bool, remove func(context.Context, string) error) (any, error) {
	if strings.TrimSpace(id) == "" {
		return nil, fail("bad_arguments", "id is required")
	}
	if err := c.srv.gate.confirm(c, AskManage, summary, 1, alwaysAsk); err != nil {
		return nil, err
	}
	if err := remove(c.ctx, id); err != nil {
		return nil, err
	}
	return map[string]any{"deleted": true, "id": id}, nil
}
