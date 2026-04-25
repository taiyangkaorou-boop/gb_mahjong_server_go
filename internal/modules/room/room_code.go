package room

import "strings"

// CodeGenerator 是 room code 生成所需的最小随机源接口。
type CodeGenerator interface {
	NewString() string
}

// GenerateRoomCode 从任意字符串随机源中提取大写字母和数字作为房间码。
func GenerateRoomCode(generator CodeGenerator) string {
	raw := strings.ToUpper(generator.NewString())
	builder := strings.Builder{}
	builder.Grow(DefaultRoomCodeLength)
	for _, ch := range raw {
		if (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') {
			builder.WriteRune(ch)
		}
		if builder.Len() == DefaultRoomCodeLength {
			break
		}
	}
	for builder.Len() < DefaultRoomCodeLength {
		builder.WriteByte('0')
	}
	return builder.String()
}
