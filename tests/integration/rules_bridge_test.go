package integration_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/adapters/rules/gbmj"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/rules"
)

// judgeHuCase 描述一条 JudgeHu fixture 用例。
type judgeHuCase struct {
	Name            string   `json:"name"`
	HandTileCodes   []uint32 `json:"hand_tile_codes"`
	WinningTileCode uint32   `json:"winning_tile_code"`
	WantCanHu       bool     `json:"want_can_hu"`
}

// calcTingCase 描述一条 CalcTing fixture 用例。
type calcTingCase struct {
	Name          string   `json:"name"`
	HandTileCodes []uint32 `json:"hand_tile_codes"`
	WantTileCodes []uint32 `json:"want_tile_codes"`
}

// countFanCase 描述一条 CountFan fixture 用例。
type countFanCase struct {
	Name                string   `json:"name"`
	WinnerHandTileCodes []uint32 `json:"winner_hand_tile_codes"`
	WinningTileCode     uint32   `json:"winning_tile_code"`
	MinTotalFan         int32    `json:"min_total_fan"`
}

// TestGBMJBridgeFixtures 验证 Go -> cgo -> C wrapper -> GB-Mahjong 的最小调用链可用。
func TestGBMJBridgeFixtures(t *testing.T) {
	engine := gbmj.New()

	var judgeCases []judgeHuCase
	loadFixture(t, "judge_hu_cases.json", &judgeCases)
	for _, tc := range judgeCases {
		tc := tc
		t.Run("judge_hu/"+tc.Name, func(t *testing.T) {
			result, err := engine.JudgeHu(context.Background(), rules.JudgeHuInput{
				CandidateUserID: 1,
				CandidateSeatNo: 1,
				HandTileCodes:   tc.HandTileCodes,
				WinningTileCode: tc.WinningTileCode,
			})
			if err != nil {
				t.Fatalf("JudgeHu 返回错误: %v", err)
			}
			if result.CanHu != tc.WantCanHu {
				t.Fatalf("JudgeHu 结果不符合预期: got=%v want=%v", result.CanHu, tc.WantCanHu)
			}
		})
	}

	var tingCases []calcTingCase
	loadFixture(t, "calc_ting_cases.json", &tingCases)
	for _, tc := range tingCases {
		tc := tc
		t.Run("calc_ting/"+tc.Name, func(t *testing.T) {
			result, err := engine.CalcTing(context.Background(), rules.CalcTingInput{
				UserID:        1,
				SeatNo:        1,
				HandTileCodes: tc.HandTileCodes,
			})
			if err != nil {
				t.Fatalf("CalcTing 返回错误: %v", err)
			}
			if len(result.TileCodes) != len(tc.WantTileCodes) {
				t.Fatalf("CalcTing 听牌数量不符合预期: got=%v want=%v", result.TileCodes, tc.WantTileCodes)
			}
			for i := range tc.WantTileCodes {
				if result.TileCodes[i] != tc.WantTileCodes[i] {
					t.Fatalf("CalcTing 听牌内容不符合预期: got=%v want=%v", result.TileCodes, tc.WantTileCodes)
				}
			}
		})
	}

	var fanCases []countFanCase
	loadFixture(t, "count_fan_cases.json", &fanCases)
	for _, tc := range fanCases {
		tc := tc
		t.Run("count_fan/"+tc.Name, func(t *testing.T) {
			result, err := engine.CountFan(context.Background(), rules.CountFanInput{
				WinnerUserID:        1,
				WinnerSeatNo:        1,
				WinnerHandTileCodes: tc.WinnerHandTileCodes,
				WinningTileCode:     tc.WinningTileCode,
				Players:             []rules.SeatContext{{UserID: 1, SeatNo: 1}},
			})
			if err != nil {
				t.Fatalf("CountFan 返回错误: %v", err)
			}
			if result.TotalFan < tc.MinTotalFan {
				t.Fatalf("CountFan 总番数不符合预期: got=%d min=%d", result.TotalFan, tc.MinTotalFan)
			}
			if result.Summary == "" {
				t.Fatal("CountFan 应返回非空番型摘要")
			}
		})
	}
}

// loadFixture 读取一份 rules fixture JSON，并反序列化到目标结构体切片。
func loadFixture(t *testing.T, fileName string, target any) {
	t.Helper()
	fixturePath := filepath.Join("..", "fixtures", "rules", fileName)
	payload, err := os.ReadFile(fixturePath)
	if err != nil {
		t.Fatalf("读取 fixture 失败 %s: %v", fileName, err)
	}
	if err := json.Unmarshal(payload, target); err != nil {
		t.Fatalf("解析 fixture 失败 %s: %v", fileName, err)
	}
}
