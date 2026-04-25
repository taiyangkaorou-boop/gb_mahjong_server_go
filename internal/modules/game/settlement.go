package game

import (
	"sort"

	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/rules"
)

// BuildSettlementLines 根据规则引擎给出的分差结果生成最终结算视图。
func BuildSettlementLines(players []Player, result rules.CountFanResult) []SettlementLine {
	finalByUserID := make(map[int64]int32, len(players))
	for _, player := range players {
		finalByUserID[player.UserID] = player.FinalScore
	}

	lines := make([]SettlementLine, 0, len(result.ScoreLines))
	for _, line := range result.ScoreLines {
		finalScore := finalByUserID[line.UserID] + line.ScoreDelta
		finalByUserID[line.UserID] = finalScore
		lines = append(lines, SettlementLine{
			UserID:     line.UserID,
			SeatNo:     line.SeatNo,
			ScoreDelta: line.ScoreDelta,
			FinalScore: finalScore,
		})
	}

	sort.SliceStable(lines, func(i, j int) bool {
		if lines[i].FinalScore == lines[j].FinalScore {
			return lines[i].SeatNo < lines[j].SeatNo
		}
		return lines[i].FinalScore > lines[j].FinalScore
	})
	for i := range lines {
		lines[i].Rank = int32(i + 1)
	}
	sort.SliceStable(lines, func(i, j int) bool {
		return lines[i].SeatNo < lines[j].SeatNo
	})
	return lines
}
