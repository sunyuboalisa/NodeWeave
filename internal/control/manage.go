package control

import (
	"errors"
)

var ErrRoomGone = errors.New("原网络已销毁或邀请码已失效")

type RoomChange struct {
	ID                               int
	Code, PreviousName, PreviousCIDR string
	Name, CIDR, Confirm              string
}
