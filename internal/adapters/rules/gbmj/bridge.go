package gbmj

/*
#cgo CXXFLAGS: -std=c++17 -I${SRCDIR}/../../../../third_party/GB-Mahjong/mahjong -I${SRCDIR}/../../../../third_party/GB-Mahjong/console
#cgo LDFLAGS: -lstdc++
#include "wrapper.h"
#include <stdlib.h>
*/
import "C"

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"unsafe"

	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/rules"
)

// Bridge 是基于 GB-Mahjong C++ 库的 RuleEngine 适配实现。
type Bridge struct{}

// New 创建一个可直接注入 rules.RuleEngine 的 GB-Mahjong 适配器。
func New() *Bridge {
	return &Bridge{}
}

// JudgeHu 调用 GB-Mahjong 判断当前 14 张手牌是否构成和牌。
func (*Bridge) JudgeHu(_ context.Context, input rules.JudgeHuInput) (rules.JudgeHuResult, error) {
	handString, err := encodeWinningHandString(input.HandTileCodes, input.WinningTileCode)
	if err != nil {
		return rules.JudgeHuResult{}, err
	}

	cHand := C.CString(handString)
	defer C.free(unsafe.Pointer(cHand))

	var canHu C.int
	var cErr *C.char
	if ret := C.gbmj_judge_hu(cHand, &canHu, &cErr); ret != 0 {
		return rules.JudgeHuResult{}, wrapCError("judge hu", cErr)
	}
	return rules.JudgeHuResult{CanHu: canHu == 1}, nil
}

// CalcTing 调用 GB-Mahjong 计算当前 13 张手牌的听牌列表。
func (*Bridge) CalcTing(_ context.Context, input rules.CalcTingInput) (rules.CalcTingResult, error) {
	handString, err := encodeReadyHandString(input.HandTileCodes)
	if err != nil {
		return rules.CalcTingResult{}, err
	}

	cHand := C.CString(handString)
	defer C.free(unsafe.Pointer(cHand))

	tiles := make([]C.int, 64)
	var count C.int
	var cErr *C.char
	if ret := C.gbmj_calc_ting(cHand, &tiles[0], C.int(len(tiles)), &count, &cErr); ret != 0 {
		return rules.CalcTingResult{}, wrapCError("calc ting", cErr)
	}

	result := make([]uint32, 0, int(count))
	for i := 0; i < int(count); i++ {
		result = append(result, uint32(tiles[i]))
	}
	sort.Slice(result, func(i, j int) bool { return result[i] < result[j] })
	return rules.CalcTingResult{TileCodes: result}, nil
}

// CountFan 调用 GB-Mahjong 计算当前和牌的总番数和番型摘要。
func (*Bridge) CountFan(_ context.Context, input rules.CountFanInput) (rules.CountFanResult, error) {
	handString, err := encodeWinningHandString(input.WinnerHandTileCodes, input.WinningTileCode)
	if err != nil {
		return rules.CountFanResult{}, err
	}

	cHand := C.CString(handString)
	defer C.free(unsafe.Pointer(cHand))

	var totalFan C.int
	var cSummary *C.char
	var cErr *C.char
	if ret := C.gbmj_count_fan(cHand, &totalFan, &cSummary, &cErr); ret != 0 {
		return rules.CountFanResult{}, wrapCError("count fan", cErr)
	}
	defer C.gbmj_free_string(cSummary)

	result := rules.CountFanResult{
		TotalFan: int32(totalFan),
		Summary:  C.GoString(cSummary),
	}
	if len(input.Players) == 0 {
		return result, nil
	}

	loserCount := int32(len(input.Players) - 1)
	for _, player := range input.Players {
		delta := int32(0)
		if player.UserID == input.WinnerUserID {
			delta = int32(totalFan)
		} else if loserCount > 0 {
			delta = -int32(totalFan) / loserCount
		}
		result.ScoreLines = append(result.ScoreLines, rules.ScoreLine{
			UserID:     player.UserID,
			SeatNo:     player.SeatNo,
			ScoreDelta: delta,
		})
	}
	return result, nil
}

// wrapCError 把 wrapper 返回的 C 字符串错误转换为 Go error。
func wrapCError(action string, cErr *C.char) error {
	defer C.gbmj_free_string(cErr)
	if cErr == nil {
		return fmt.Errorf("%s: unknown gbmj error", action)
	}
	return fmt.Errorf("%s: %s", action, C.GoString(cErr))
}

// encodeReadyHandString 把 13 张手牌编码为 GB-Mahjong 可解析的听牌字符串。
func encodeReadyHandString(handTileCodes []uint32) (string, error) {
	if len(handTileCodes) == 0 {
		return "", fmt.Errorf("calc ting requires non-empty hand tiles")
	}
	compact, err := encodeTilesCompact(handTileCodes)
	if err != nil {
		return "", err
	}
	return compact + " ", nil
}

// encodeWinningHandString 把 13 张手牌与第 14 张和牌编码为 GB-Mahjong 可解析字符串。
func encodeWinningHandString(handTileCodes []uint32, winningTileCode uint32) (string, error) {
	if len(handTileCodes) == 0 || winningTileCode == 0 {
		return "", fmt.Errorf("winning hand requires hand tiles and winning tile")
	}
	compact, err := encodeTilesCompact(handTileCodes)
	if err != nil {
		return "", err
	}
	winningTile, err := encodeSingleTile(winningTileCode)
	if err != nil {
		return "", err
	}
	return compact + winningTile, nil
}

// encodeTilesCompact 把紧凑牌编码列表转换为 GB-Mahjong 字符串格式。
func encodeTilesCompact(tileCodes []uint32) (string, error) {
	if len(tileCodes) == 0 {
		return "", fmt.Errorf("tile code list is empty")
	}

	sorted := append([]uint32(nil), tileCodes...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })

	var (
		wan    []byte
		tiao   []byte
		bing   []byte
		honors []byte
	)
	for _, code := range sorted {
		switch {
		case code >= 1 && code <= 9:
			wan = append(wan, byte('0'+code))
		case code >= 10 && code <= 18:
			tiao = append(tiao, byte('0'+code-9))
		case code >= 19 && code <= 27:
			bing = append(bing, byte('0'+code-18))
		case code >= 28 && code <= 34:
			honor, err := honorCodeToChar(code)
			if err != nil {
				return "", err
			}
			honors = append(honors, honor)
		default:
			return "", fmt.Errorf("unsupported gbmj tile code: %d", code)
		}
	}

	builder := strings.Builder{}
	if len(wan) != 0 {
		builder.Write(wan)
		builder.WriteByte('m')
	}
	if len(tiao) != 0 {
		builder.Write(tiao)
		builder.WriteByte('s')
	}
	if len(bing) != 0 {
		builder.Write(bing)
		builder.WriteByte('p')
	}
	if len(honors) != 0 {
		builder.Write(honors)
	}
	return builder.String(), nil
}

// encodeSingleTile 把单张牌编码为 GB-Mahjong 可解析的字符串。
func encodeSingleTile(tileCode uint32) (string, error) {
	switch {
	case tileCode >= 1 && tileCode <= 9:
		return fmt.Sprintf("%dm", tileCode), nil
	case tileCode >= 10 && tileCode <= 18:
		return fmt.Sprintf("%ds", tileCode-9), nil
	case tileCode >= 19 && tileCode <= 27:
		return fmt.Sprintf("%dp", tileCode-18), nil
	case tileCode >= 28 && tileCode <= 34:
		honor, err := honorCodeToChar(tileCode)
		if err != nil {
			return "", err
		}
		return string(honor), nil
	default:
		return "", fmt.Errorf("unsupported gbmj tile code: %d", tileCode)
	}
}

// honorCodeToChar 把 GB-Mahjong 字牌编码转换为字符表示。
func honorCodeToChar(tileCode uint32) (byte, error) {
	switch tileCode {
	case 28:
		return 'E', nil
	case 29:
		return 'S', nil
	case 30:
		return 'W', nil
	case 31:
		return 'N', nil
	case 32:
		return 'C', nil
	case 33:
		return 'F', nil
	case 34:
		return 'P', nil
	default:
		return 0, fmt.Errorf("unsupported honor tile code: %d", tileCode)
	}
}
