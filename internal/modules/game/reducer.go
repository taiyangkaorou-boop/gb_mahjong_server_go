package game

// ApplyEvent 把对局领域事件应用到最小投影视图，供单测验证事件可重建性。
func ApplyEvent(state Projection, event interface{}) Projection {
	switch current := event.(type) {
	case MatchStartedEvent:
		for _, view := range current.Views {
			state.MatchID = view.MatchID
			state.State = view.State
			state.CurrentTurnSeat = view.CurrentTurnSeat
			state.StartedAt = view.StartedAt
			state.AvailableActions = map[int64][]ActionOption{}
			for userID, userView := range current.Views {
				state.AvailableActions[userID] = cloneOptions(userView.AvailableActions)
			}
			break
		}
	case TileDiscardedEvent:
		state.LatestDiscard = cloneTilePtr(&current.Tile)
		state.State = MatchStateWaitAction
	case ActionWindowOpenedEvent:
		if state.AvailableActions == nil {
			state.AvailableActions = make(map[int64][]ActionOption)
		}
		for userID, view := range current.Views {
			state.AvailableActions[userID] = cloneOptions(view.Options)
		}
		if len(current.Views) != 0 {
			state.State = MatchStateWaitDiscard
			if current.CurrentTurnSeat != 0 {
				state.CurrentTurnSeat = current.CurrentTurnSeat
			}
		}
	case SettlementCompletedEvent:
		state.State = MatchStateFinished
		state.SettlementLines = cloneSettlementLines(current.Lines)
	}
	return state
}
