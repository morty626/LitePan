package executor_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"litepan/internal/domain"
	"litepan/internal/mediaorganize/executor"
	"litepan/internal/mediaorganize/planner"
	"litepan/internal/mediaorganize/recognition"
)

// A directory-based AI guess used to give advertisements a valid movie ID.
type packageRecognizer struct{ inputs []string }

func (*packageRecognizer) Available() bool { return true }
func (r *packageRecognizer) Enhance(_ context.Context, req recognition.BatchRequest) (recognition.BatchResult, error) {
	var result recognition.BatchResult
	year := 2026
	for _, w := range req.Works {
		for _, f := range w.Files {
			r.inputs = append(r.inputs, f.Name)
		}
		result.Items = append(result.Items, recognition.WorkResult{WorkID: w.WorkID, Recognized: true, Title: "奥德赛", Year: &year, MediaType: "movie"})
	}
	return result, nil
}

func TestOrganizeThreeReleasePackagesExcludesAdvertisements(t *testing.T) {
	checkOdysseyPackages(t, false)
}

func TestSameYearOdysseyPackagesRequireManualID(t *testing.T) {
	checkOdysseyPackages(t, true)
}

func checkOdysseyPackages(t *testing.T, ambiguous bool) {
	t.Helper()
	const prefix = "【更多高清影视请访问 www.example.com】奥德赛[中文字幕+特效字幕].The.Odyssey.2026.USA.V2."
	const ad = "【更多高品质资源请访问 www.example.com】【更多高品质资源请访问 www.example.com】"
	const stem = "The Odyssey 2026 USA V2 BluRay 2160p DTS-HDMA5.1 HDR10 x265 10bit-DreamHD"
	fs := &simulatedFS{dirs: map[string][]domain.FileItem{
		"src": {
			{ID: "btm", Name: "The.Odyssey.2026.2160p.Hybrid.UHD.BluRay.REMUX.DV.HDR10+.MULTi.DTS.MA.H265-BTM", IsDir: true},
			{ID: "encode", Name: prefix + "BluRay.2160p.DTS-HDMA5.1.HDR10.x265.10bit-DreamHD", IsDir: true},
			{ID: "remux", Name: prefix + "BluRay.Remux.UHD.HDR10.2160p.DTS-HDMA5.1-DreamHD", IsDir: true},
		},
		"btm":    {{ID: "film1", Name: "The.Odyssey.2026.2160p.mkv", Size: 97921926465}, {ID: "text", Name: "Audio List.txt", Size: 71}},
		"encode": {{ID: "film2", Name: stem + ".mkv", Size: 32759299492}, {ID: "info", Name: stem + ".nfo"}},
		"remux":  {{ID: "film3", Name: "The Odyssey 2026 USA V2 BluRay Remux UHD HDR10 2160p DTS-HDMA5.1-DreamHD.mkv", Size: 88445129584}},
	}}
	for _, src := range []string{"encode", "remux"} {
		fs.dirs[src] = append(fs.dirs[src], domain.FileItem{ID: src + "-mp4", Name: ad + ".MP4", Size: 296080}, domain.FileItem{ID: src + "-mkv", Name: ad + ".MKV", Size: 636976})
	}
	tmdb := &plannerMockTMDB{searchFn: func(q string, _ *int) []map[string]any {
		if q == "奥德赛" || q == "奥德赛 The Odyssey" || strings.EqualFold(q, "The Odyssey") {
			hits := []map[string]any{{"id": 1368337, "title": "奥德赛", "original_title": "The Odyssey", "release_date": "2026-07-15"}}
			if ambiguous {
				hits = append(hits, map[string]any{"id": 1698863, "title": "奥德赛", "original_title": "The Odyssey", "release_date": "2026-07-03"})
			}
			return hits
		}
		return nil
	}}
	ai := &packageRecognizer{}
	build := func() *planner.Planner {
		p := planner.New(context.Background(), fs, 1, planner.TaskConfig{TargetDirectoryID: "src", TargetRootID: "library", ActionType: "move", UseTMDB: true, MediaType: "auto", Recursive: true},
			planner.Settings{"mo_tmdb_api_key": "test", "mo_tmdb_request_interval_ms": 1}, "three-packs", tmdb, nil, nil, nil)
		p.SetRecognitionEnhancer(ai)
		return p
	}
	for i := 0; i < 2; i++ {
		plan, err := build().Build()
		if err != nil {
			t.Fatal(err)
		}
		if ambiguous && i == 0 {
			needs, _ := plan.Diagnostics["needs_match"].([]map[string]any)
			if len(plan.Actions) != 0 || len(needs) != 3 {
				t.Fatalf("ambiguous result acted on files or lost work groups: actions=%+v needs=%+v", plan.Actions, needs)
			}
			for _, work := range needs {
				candidates, _ := work["candidates"].([]map[string]any)
				ids, _ := work["source_ids"].([]string)
				if len(candidates) < 2 || len(ids) != 1 || !strings.HasPrefix(ids[0], "film") || !strings.Contains(fmt.Sprint(work["reason"]), "{tmdb-1368337}") || !strings.Contains(fmt.Sprint(work["reason"]), "{tmdb-1698863}") {
					t.Fatalf("missing the selectable IDs or incorrect source: %+v", work)
				}
				group := planner.ManualMatchGroup{GroupUID: work["group_uid"].(string), MediaKind: "movie", DirID: work["dir_id"].(string), DirName: work["dir_name"].(string), SourceIDs: ids}
				manual, err := build().ReplanMatchedGroup(group, map[string]any{"id": 1368337, "title": "奥德赛", "original_title": "The Odyssey", "release_date": "2026-07-15"})
				if err != nil {
					t.Fatal(err)
				}
				if _, err := executor.New(context.Background(), fs, manual, 1, false, nil, nil).Apply(); err != nil {
					t.Fatal(err)
				}
			}
			continue
		}
		for _, a := range plan.Actions {
			if (a.SourceID == "encode" || a.SourceID == "remux") && a.Kind == "move_and_rename_dir" {
				t.Errorf("pass %d: mixed release folder scheduled for a whole move: %s", i+1, a.SourceID)
			}
			if strings.HasPrefix(a.SourceName, "【更多高品质资源") {
				t.Errorf("pass %d: ad in action %s -> %q", i+1, a.SourceID, a.TargetName)
			}
			if strings.HasPrefix(a.SourceID, "film") && (a.Metadata["media_kind"] != "movie" || a.Metadata["tmdb_id"] != "1368337") {
				t.Errorf("main file misidentified: %+v", a)
			}
		}
		if _, err := executor.New(context.Background(), fs, plan, 1, false, nil, nil).Apply(); err != nil {
			t.Fatal(err)
		}
	}
	if len(ai.inputs) != 0 {
		t.Errorf("唯一匹配和同名同年歧义均无需 AI，实际送入 AI 的文件：%v", ai.inputs)
	}
	target := "library/奥德赛 (2026) {tmdb-1368337}"
	if len(fs.dirs["library"]) != 1 || len(fs.dirs[target]) != 4 {
		t.Fatalf("expected one folder, three movies and one sidecar; library=%+v files=%+v", fs.dirs["library"], fs.dirs[target])
	}
	got := map[string]bool{}
	for _, item := range fs.dirs[target] {
		got[item.ID] = true
	}
	for _, id := range []string{"film1", "film2", "film3", "info"} {
		if !got[id] {
			t.Errorf("missing %s", id)
		}
	}
	for _, src := range []string{"encode", "remux"} {
		if len(fs.dirs[src]) != 2 {
			t.Fatalf("%s: expected both ads to stay at source: %+v", src, fs.dirs[src])
		}
		for _, v := range fs.dirs[src] {
			if !strings.HasPrefix(v.Name, ad) {
				t.Errorf("source changed: %+v", v)
			}
		}
	}
}

func TestRenameWithTMDBOffLeavesAdvertisementDirectoryInPlace(t *testing.T) {
	const dirName = "测试短片.2026.1080p.BluRay"
	fs := &simulatedFS{dirs: map[string][]domain.FileItem{
		"src": {{ID: "work", Name: dirName, IsDir: true}},
		"work": {{ID: "short", Name: "测试短片.2026.1080p.BluRay.mkv", Size: 296080},
			{ID: "ad", Name: "【请访问 www.example.com】.mkv", Size: 296080}},
	}}
	p := planner.New(context.Background(), fs, 1, planner.TaskConfig{
		TargetDirectoryID: "src", ActionType: "rename", MediaType: "movie", Recursive: true,
	}, nil, "offline", nil, nil, nil, nil)
	plan, err := p.Build()
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Skipped) != 1 || plan.Skipped[0]["file_id"] != "ad" || plan.Skipped[0]["reason"] != "发行站广告文件" {
		t.Fatalf("unexpected skips: %+v", plan.Skipped)
	}
	if _, err := executor.New(context.Background(), fs, plan, 1, false, nil, nil).Apply(); err != nil {
		t.Fatal(err)
	}
	if fs.dirs["src"][0].Name != dirName || fs.dirs["work"][1].Name != "【请访问 www.example.com】.mkv" ||
		fs.dirs["work"][0].Name == "测试短片.2026.1080p.BluRay.mkv" {
		t.Fatalf("unexpected directory or file rename: %+v", fs.dirs)
	}
}
