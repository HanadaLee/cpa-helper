package app

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"unicode/utf8"
)

// Local annotations are not Core provider names, prefixes or credential IDs.
type upstreamAnnotation struct {
	DisplayName string `json:"display_name"`
	Remark      string `json:"remark"`
}

func upstreamAnnotationID(section string, item map[string]any) string {
	if section == "openai-compatibility" {
		return upstreamCooldownGroupControlID(section, firstUpstreamString(item, "name"), firstUpstreamString(item, "base-url"))
	}
	return upstreamCooldownTargetID(section, item, "")
}

func (v *upstreamAnnotation) normalize() error {
	v.DisplayName = strings.TrimSpace(v.DisplayName)
	v.Remark = strings.TrimSpace(v.Remark)
	if strings.ContainsAny(v.DisplayName, "\r\n\x00") || utf8.RuneCountInString(v.DisplayName) > 128 {
		return validationError("显示名称必须为单行，最多 128 个字符")
	}
	if strings.ContainsRune(v.Remark, 0) || utf8.RuneCountInString(v.Remark) > 1000 {
		return validationError("上游备注最多 1000 个字符")
	}
	return nil
}

type upstreamAnnotations map[string]upstreamAnnotation

func (a *App) loadUpstreamAnnotations(ctx context.Context, section string) (upstreamAnnotations, error) {
	query := "SELECT upstream_id, display_name, remark FROM upstream_annotations"
	var args []any
	if section != "" {
		query += " WHERE section = ?"
		args = append(args, section)
	}
	rows, err := a.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	values := make(upstreamAnnotations)
	for rows.Next() {
		var id string
		var v upstreamAnnotation
		if err := rows.Scan(&id, &v.DisplayName, &v.Remark); err != nil {
			return nil, err
		}
		values[id] = v
	}
	return values, rows.Err()
}

func (values upstreamAnnotations) attach(section string, items []any) {
	for _, raw := range items {
		if item, ok := raw.(map[string]any); ok {
			delete(item, "_helper")
			delete(item, "_helper_edit")
			if v, ok := values[upstreamAnnotationID(section, item)]; ok {
				item["_helper"] = v
			}
		}
	}
}

func upstreamAnnotationCounts(section string, items []any) map[string]int {
	counts := map[string]int{}
	for _, raw := range items {
		if item, ok := raw.(map[string]any); ok {
			counts[upstreamAnnotationID(section, item)]++
		}
	}
	return counts
}

// A display-only edit checks the snapshot the user saw without triggering a Core
// PUT, credential synchronization or a cooldown state transition.
func (a *App) editUpstreamAnnotation(w http.ResponseWriter, r *http.Request, section string) error {
	var req struct {
		Revision string              `json:"revision"`
		Index    *int                `json:"index"`
		Value    *upstreamAnnotation `json:"value"`
		Previous *upstreamAnnotation `json:"previous"`
	}
	if err := decodeJSON(r, &req); err != nil {
		return err
	}
	if req.Index == nil || req.Value == nil || req.Previous == nil || req.Revision == "" {
		return validationError("缺少上游标识或名称备注")
	}
	if err := req.Value.normalize(); err != nil {
		return err
	}
	cfg, err := a.loadConfig(r.Context())
	if err != nil {
		return err
	}
	snapshot, err := a.loadUpstreamSectionsSnapshot(r, cfg, false)
	if err != nil {
		return err
	}
	items := snapshot.Sections[section]
	if snapshot.Revision != req.Revision || *req.Index < 0 || *req.Index >= len(items) {
		return conflictError("上游配置已变更，请刷新后重试")
	}
	item, _ := items[*req.Index].(map[string]any)
	id := upstreamAnnotationID(section, item)
	if id == "" || upstreamAnnotationCounts(section, items)[id] != 1 {
		return conflictError("无法唯一识别上游，请检查重复的配置")
	}
	if err := a.applyUpstreamAnnotations(r.Context(), section, upstreamAnnotations{id: *req.Previous}, upstreamAnnotations{id: *req.Value}); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, req.Value)
	return nil
}

// Only explicit edits are applied. Untouched rows may have been renamed by
// another user since the Core revision was read.
func planUpstreamAnnotations(section string, items []any, previous upstreamAnnotations) (upstreamAnnotations, error) {
	counts := upstreamAnnotationCounts(section, items)
	changes := upstreamAnnotations{}
	for id := range previous {
		if counts[id] == 0 {
			changes[id] = upstreamAnnotation{}
		}
	}
	for _, raw := range items {
		item := raw.(map[string]any)
		delete(item, "_helper")
		edit, ok := item["_helper_edit"]
		delete(item, "_helper_edit")
		if !ok {
			continue
		}
		id := upstreamAnnotationID(section, item)
		if id == "" || counts[id] != 1 {
			return nil, conflictError("无法唯一识别上游，请检查重复的配置")
		}
		data, err := json.Marshal(edit)
		var v upstreamAnnotation
		if edit == nil || err != nil || json.Unmarshal(data, &v) != nil {
			return nil, validationError("上游显示名称或备注格式无效")
		}
		if err := v.normalize(); err != nil {
			return nil, err
		}
		if v != previous[id] {
			changes[id] = v
		}
	}
	return changes, nil
}

func (a *App) applyUpstreamAnnotations(ctx context.Context, section string, prev, changes upstreamAnnotations) error {
	if len(changes) == 0 {
		return nil
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for id, v := range changes {
		old := prev[id]
		if v == old {
			continue
		}
		query := "DELETE FROM upstream_annotations WHERE upstream_id=? AND display_name=? AND remark=?"
		args := []any{id, old.DisplayName, old.Remark}
		switch {
		case old == (upstreamAnnotation{}):
			query = "INSERT INTO upstream_annotations (upstream_id,section,display_name,remark) VALUES (?,?,?,?) ON CONFLICT (upstream_id) DO NOTHING"
			args = []any{id, section, v.DisplayName, v.Remark}
		case v != (upstreamAnnotation{}):
			query = "UPDATE upstream_annotations SET display_name=?,remark=? WHERE upstream_id=? AND display_name=? AND remark=?"
			args = append([]any{v.DisplayName, v.Remark}, args...)
		}
		res, err := tx.ExecContext(ctx, query, args...)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n != 1 {
			return conflictError("上游显示名称或备注已变更，请刷新后重试")
		}
	}
	return tx.Commit()
}
