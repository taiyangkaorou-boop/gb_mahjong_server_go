package game

// ResolveFirstClaim 按“出牌者下家起顺时针”的优先级返回第一个可生效的声明动作。
func ResolveFirstClaim(window *ResponseWindow) (int32, Claim, bool) {
	if window == nil {
		return 0, Claim{}, false
	}
	for _, seatNo := range window.PendingSeats {
		if claim, ok := window.ClaimsBySeat[seatNo]; ok {
			return seatNo, claim, true
		}
		if !window.PassBySeat[seatNo] {
			return 0, Claim{}, false
		}
	}
	return 0, Claim{}, false
}

// AllResponsesCompleted 判断当前响应窗口是否已经没有待决用户。
func AllResponsesCompleted(window *ResponseWindow) bool {
	if window == nil {
		return true
	}
	for _, seatNo := range window.PendingSeats {
		if _, claimed := window.ClaimsBySeat[seatNo]; claimed {
			continue
		}
		if !window.PassBySeat[seatNo] {
			return false
		}
	}
	return true
}
