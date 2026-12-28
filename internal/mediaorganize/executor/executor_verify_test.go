package executor

import (
	"context"
	"testing"

	"litepan/internal/domain"
	"litepan/internal/mediaorganize/moplan"
)

type wholeMoveListing struct {
	FileService
	items []domain.FileItem
}

func (fs wholeMoveListing) List(context.Context, int64, string, bool) ([]domain.FileItem, error) {
	return fs.items, nil
}

func TestWholeMoveRequiresBothTargetAndTVMetadataMatch(t *testing.T) {
	for _, tc := range []struct {
		name, target, status, extra string
		want                        bool
	}{
		{"同目标及海报", "ref:show", "", "poster.jpg", true},
		{"其他目标", "ref:other", "", "poster.jpg", false},
		{"已跳过", "ref:show", "skipped", "poster.jpg", false},
		{"已失败", "ref:show", "failed", "poster.jpg", false},
		{"非海报图片", "ref:show", "", "日记.jpg", false},
		{"未启用扩展名", "ref:show", "", "poster.png", false},
		{"计划外广告", "ref:show", "", "【请访问 www.example.com】.MP4", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fs := wholeMoveListing{items: []domain.FileItem{{ID: "ep", Name: "S01E01.mkv"}, {ID: "extra", Name: tc.extra}}}
			plan := &moplan.Plan{
				Actions: []moplan.PlanAction{{
					Kind: moplan.ActionKindRelocate, SourceID: "ep", SourceParentID: "src",
					TargetParentID: tc.target, Status: tc.status,
				}},
				Diagnostics: map[string]any{"meta_followers": []map[string]any{{
					"source_dir_id": "src", "scope": "tv_root", "meta_exts": []string{"jpg"},
				}}},
			}
			e := New(t.Context(), fs, plan, 1, false, nil, nil)
			if got := e.canWholeDirMove("src", "测试剧", "ref:show"); got != tc.want {
				t.Fatalf("canWholeDirMove = %v, want %v", got, tc.want)
			}
		})
	}
}
