package main

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/pkg/errors"
	"golang.org/x/term"
)

const (
	skewerSpeed       = 100 * time.Millisecond
	maxRecursiveDepth = 20
)

type CursorCode = string

const (
	Return     CursorCode = "\r"
	Clear      CursorCode = "\033[2K"
	MoveUpLine CursorCode = "\033[1F"
	NewLine    CursorCode = "\n"
)

func main() {
	b, _ := FromString(`#########
#....S..#
#.s.@\..#
#.....?.#
#..L./T.#
#.......#
#########`)
	b.Draw(false)
	input := make(chan Input)
	go ListenToInput(input)
	for i := range input {
		if i == Exit {
			break
		}
		if i == Solve {
			b.Solve(true)
			continue
		}
		b.HandleInput(i, true)
		b.Draw(true)
	}
}

type Board struct {
	Message  string
	Width    byte
	Height   byte
	IsAiming bool
	Win      bool
	Data     []State
	History  [][]State
}

func New(width, height byte) *Board {
	data := make([]State, width*height)
	return &Board{
		Width:  width,
		Height: height,
		Data:   data,
	}

}

func (b *Board) Solve(draw bool) bool {
	path := solve(&Board{
		Width:  b.Width,
		Height: b.Height,
		Data:   copyData(b.Data),
	}, nil, nil)
	if path == nil {
		b.Message = "Board is Unsolvable"
		if draw {
			b.Draw(true)
		}
		return false
	}
	b.Win = true
	if !draw {
		for _, i := range path {
			b.HandleInput(i, false)
		}
	} else {
		b.Draw(true)
		for _, i := range path {
			time.Sleep(skewerSpeed * 2)
			b.HandleInput(i, true)
			b.Draw(true)
		}
	}
	return true
}

var directions = [4]Input{Up, Down, Left, Right}

func solve(c *Board, path []Input, visited []string) []Input {
	if len(path) > maxRecursiveDepth {
		return nil
	}
	for _, i := range directions {
		if c.shootSkewer(i, false) {
			// add the skewer aim and shoot input
			return append(path, Aim, i)
		}
	}
moveLoop:
	for _, i := range directions {
		orig := copyData(c.Data)
		if c.movePieces(i, false) {
			cStr := string(c.Data)
			for _, prev := range visited {
				if prev == cStr { // can convert to string since it is an array of bytes
					c.Data = orig
					continue moveLoop
				}
			}

			if v := solve(
				&Board{Width: c.Width, Height: c.Height, Data: copyData(c.Data)},
				append(path, i),
				append(visited, cStr),
			); v != nil {
				return v
			}
			c.Data = orig
		}
	}
	return nil
}

func (b *Board) Draw(clear bool) {
	if clear {
		for i := byte(0); i < b.Height; i++ {
			fmt.Print(Return, Clear, MoveUpLine)
		}
	}
	fmt.Print(Return, Clear, b.Message, NewLine)
	fmt.Print(Return, b.String(true))
}

func (b *Board) Set(x, y byte, v State) {
	if y >= b.Height || x >= b.Width {
		return
	}
	b.Data[y*b.Width+x] = v
}

func (b *Board) Get(x, y byte) State {
	if y >= b.Height || x >= b.Width {
		return Empty
	}
	return b.Data[y*b.Width+x]
}

func (b *Board) Peek(x, y byte, i Input) (State, byte, byte) {
	switch i {
	case Up:
		if y == 0 {
			return Solid, x, y
		}
		y--
	case Down:
		if y == byte(255) {
			return Solid, x, y
		}
		y++
	case Right:
		if x == byte(255) {
			return Solid, x, y
		}
		x++
	case Left:
		if x == 0 {
			return Solid, x, y
		}
		x--
	default:
		return b.Get(x, y), x, y
	}

	if y >= b.Height || x >= b.Width {
		return Solid, x, y
	}
	return b.Get(x, y), x, y
}

func (b *Board) String(draw bool) string {
	sb := strings.Builder{}
	for i := range b.Data {
		if i != 0 && i%int(b.Width) == 0 {
			if draw {
				sb.WriteString("\n\r")
			} else {
				sb.WriteString("\n")
			}
		}
		ent := b.Data[i]
		sb.WriteString(StateString(ent))
	}
	return sb.String()
}

func (b *Board) Serialize() []byte {
	return nil
}

func (b *Board) ForEach(f func(x, y byte, ent State) bool) {
	for i := range b.Data {
		if !f(byte(i%int(b.Width)), byte(i/int(b.Width)), b.Data[i]) {
			break
		}
	}
}

func (b *Board) Find(f func(x, y byte, ent State) bool) (byte, byte, State) {
	var x byte
	var y byte
	var ent State
	for i := range b.Data {
		x = byte(i % int(b.Width))
		y = byte(i / int(b.Width))
		ent = b.Data[i]
		if f(x, y, ent) {
			return x, y, ent
		}
	}
	return 0, 0, Empty
}

func (b *Board) HandleInput(i Input, draw bool) {
	b.Message = ""
	switch i {
	case Aim:
		b.IsAiming = true
		return
	case Cancel:
		b.IsAiming = false
		return
	case Undo:
		if len(b.History) > 0 {
			b.Data = b.History[len(b.History)-1]
			b.History = b.History[:len(b.History)-1]
			b.IsAiming = false
		}
		return
	case Restart:
		if len(b.History) > 0 {
			b.Data = b.History[0]
			b.History = nil
			b.IsAiming = false
		}
		return
	case Exit:
		return
	}
	if b.IsAiming {
		b.shootSkewer(i, draw)
		b.IsAiming = false
	} else {
		b.movePieces(i, true)
	}
}

func (b *Board) movePieces(i Input, saveHistory bool) bool {
	var moves []Move
	var peek State
	var endX, endY byte
	invalidPlayerMove := false
	b.ForEach(func(x, y byte, ent State) bool {
		switch ent {
		case Player, Tomato, Onion, MushroomAwake:
			switch ent {
			case Onion:
				var backwardsInput Input
				switch i {
				case Up:
					backwardsInput = Down
				case Down:
					backwardsInput = Up
				case Left:
					backwardsInput = Right
				case Right:
					backwardsInput = Left
				}
				peek, endX, endY = b.Peek(x, y, backwardsInput)
			default:
				peek, endX, endY = b.Peek(x, y, i)
			}
			switch peek {
			case Walkable, Player, Tomato, Onion, MushroomAwake:
				moves = append(moves, Move{ent, x, y, endX, endY, false})
			default:
				if ent == Player {
					invalidPlayerMove = true
					// player bumped into solid thing
					return false
				}
				moves = append(moves, Move{ent, x, y, x, y, false})
			}
		}
		return true
	})

	if len(moves) == 0 || invalidPlayerMove {
		return false
	}

	var copied []State
	if saveHistory {
		copied = copyData(b.Data)
	}

	dirty := true
dirtyCheck:
	for dirty {
		for a := range moves {
			for b := range moves {
				if a != b && (!moves[a].Disabled || !moves[b].Disabled) && ((moves[a].EndX == moves[b].EndX && moves[a].EndY == moves[b].EndY) || (moves[a].EndX == moves[b].StartX && moves[a].EndY == moves[b].StartY && moves[b].EndX == moves[a].StartX && moves[b].EndY == moves[a].StartY)) {
					if moves[a].Ent == Player || moves[b].Ent == Player {
						// player bumped into something
						return false
					}
					moves[a].Disabled = true
					moves[a].EndX = moves[a].StartX
					moves[a].EndY = moves[a].StartY
					moves[b].Disabled = true
					moves[b].EndX = moves[b].StartX
					moves[b].EndY = moves[b].StartY

					continue dirtyCheck
				}
			}
		}
		dirty = false
	}
	for _, m := range moves {
		m.ApplyBegin(b)
	}
	for _, m := range moves {
		m.ApplyEnd(b)
	}
	b.ForEach(func(x, y byte, state State) bool {
		switch state {
		case MushroomAwake:
			b.Set(x, y, MushroomAsleep)
		case MushroomAsleep:
			b.Set(x, y, MushroomAwake)
		}
		return true
	})
	if saveHistory {
		b.History = append(b.History, copied)
	}
	return true
}

type Travel struct {
	X   byte
	Y   byte
	Dir Input
}

func (b *Board) shootSkewer(i Input, draw bool) bool {
	x, y, ent := b.Find(func(x, y byte, ent State) bool {
		return ent == Player
	})
	if ent == Empty {
		// if there is no player, then... I guess you win!
		return true
	}

	var travelPoints []Travel
	travelPoints = append(travelPoints, Travel{x, y, i})
	var t Travel
	var killedPlayer bool
travelLoop:
	for {
		t = travelPoints[len(travelPoints)-1]
		ent, x, y = b.Peek(t.X, t.Y, t.Dir)
		t.X = x
		t.Y = y
		switch ent {
		case Solid:
			break travelLoop
		case PipeTL:
			switch t.Dir {
			case Up, Left:
				break travelLoop
			case Down:
				t.Dir = Left
			case Right:
				t.Dir = Up
			}
		case PipeTR:
			switch t.Dir {
			case Up, Right:
				break travelLoop
			case Down:
				t.Dir = Right
			case Left:
				t.Dir = Up
			}
		case PipeBL:
			switch t.Dir {
			case Down, Left:
				break travelLoop
			case Up:
				t.Dir = Left
			case Right:
				t.Dir = Down
			}
		case PipeBR:
			switch t.Dir {
			case Down, Right:
				break travelLoop
			case Up:
				t.Dir = Right
			case Left:
				t.Dir = Down
			}
		case Player:
			killedPlayer = true
		}
		for i := range travelPoints {
			if t == travelPoints[i] {
				break travelLoop
			}
		}
		travelPoints = append(travelPoints, t)
	}

	c := &Board{
		Width:  b.Width,
		Height: b.Height,
		Data:   copyData(b.Data),
	}

	for _, t := range travelPoints {
		c.Set(t.X, t.Y, dirToSkewerState(t.Dir))
		if draw {
			c.Draw(true)
			time.Sleep(skewerSpeed)
		}
	}
	if killedPlayer {
		b.Message = "You Skewered Yourself"
		return false
	}

	_, _, ent = c.Find(func(x byte, y byte, ent State) bool {
		switch ent {
		case Meat, Tomato, Onion, MushroomAsleep, MushroomAwake:
			return true
		}
		return false
	})
	if ent == Empty {
		b.Message = "You Win!"
		b.Win = true
		return true
	}
	return false
}

func copyData(data []State) []State {
	copied := make([]State, len(data))
	copy(copied, data)
	return copied
}

func dirToSkewerState(i Input) State {
	switch i {
	case Up:
		return SkewerUp
	case Down:
		return SkewerDown
	case Left:
		return SkewerLeft
	case Right:
		return SkewerRight
	default:
		return SkewerUp
	}
}

type Move struct {
	Ent      State
	StartX   byte
	StartY   byte
	EndX     byte
	EndY     byte
	Disabled bool
}

func (m Move) ApplyBegin(b *Board) {
	if !m.Disabled {
		b.Set(m.StartX, m.StartY, Walkable)
	}
}

func (m Move) ApplyEnd(b *Board) {
	if !m.Disabled {
		b.Set(m.EndX, m.EndY, m.Ent)
	}
}

type State = byte

const (
	Empty State = iota
	Solid
	Walkable
	Water
	PipeTL
	PipeTR
	PipeBR
	PipeBL
	SkewerUp
	SkewerDown
	SkewerLeft
	SkewerRight
	Player
	Meat
	Tomato
	Onion
	MushroomAsleep
	MushroomAwake
)

func StateString(s State) string {
	switch s {
	case Empty:
		return " "
	case Solid:
		return "#"
	case Walkable:
		return "."
	case Water:
		return "0"
	case PipeTL:
		return "/"
	case PipeTR:
		return "L"
	case PipeBR:
		return "r"
	case PipeBL:
		return "\\"
	case SkewerUp:
		return "^"
	case SkewerDown:
		return "v"
	case SkewerLeft:
		return "<"
	case SkewerRight:
		return ">"
	case Player:
		return "@"
	case Meat:
		return "M"
	case Tomato:
		return "T"
	case Onion:
		return "?"
	case MushroomAsleep:
		return "s"
	case MushroomAwake:
		return "S"
	default:
		return "="
	}
}

func StateFromString(s string) State {
	switch s {
	case "`":
		return Empty
	case " ":
		return Empty
	case "#":
		return Solid
	case ".":
		return Walkable
	case "0":
		return Water
	case "/":
		return PipeTL
	case "L":
		return PipeTR
	case "r":
		return PipeBR
	case "\\":
		return PipeBL
	case "@":
		return Player
	case "M":
		return Meat
	case "T":
		return Tomato
	case "?":
		return Onion
	case "S":
		return MushroomAwake
	case "s":
		return MushroomAsleep
	default:
		return Empty
	}
}

func FromString(data string) (*Board, error) {
	rows := strings.Split(data, "\n")
	height := len(rows)
	width := 0
	for y := range rows {
		if len(rows[y]) > width {
			width = len(rows[y])
		}
	}
	b := New(byte(width), byte(height))
	for y := range rows {
		for x := range rows[y] {
			b.Set(byte(x), byte(y), StateFromString(string(rows[y][x])))
		}
	}
	return b, nil
}

func Deserialize(data []byte) (*Board, error) {
	return nil, nil
}

type Input int

const (
	Up Input = iota
	Right
	Down
	Left
	Aim
	Cancel
	Undo
	Restart
	Exit
	Solve
)

type Keys = byte

const (
	EscapeSequence Keys = 0x1b
	LeftBracket    Keys = 0x5b
	UpArrow        Keys = 0x41
	DownArrow      Keys = 0x42
	RightArrow     Keys = 0x43
	LeftArrow      Keys = 0x44
	CtrlC          Keys = 0x03
	R              Keys = 0x72
	H              Keys = 0x68
	J              Keys = 0x6a
	K              Keys = 0x6b
	L              Keys = 0x6c
	U              Keys = 0x75
	Escape         Keys = 0x1b
	Space          Keys = 0x20
	W              Keys = 0x77
)

func ListenToInput(input chan Input) error {
	defer close(input)
	oldState, err := term.MakeRaw(int(os.Stdin.Fd()))
	if err != nil {
		return errors.Wrap(err, "failed to set terminal raw mode")
	}
	defer term.Restore(int(os.Stdin.Fd()), oldState)
	buf := make([]byte, 3) // Buffer to read potential escape sequences
	for {
		n, err := os.Stdin.Read(buf)
		if err != nil {
			return errors.Wrap(err, "failed to read input")
		}

		if n == 3 && buf[0] == EscapeSequence && buf[1] == LeftBracket { // Escape sequence for arrow keys
			switch buf[2] {
			case UpArrow:
				input <- Up
			case DownArrow:
				input <- Down
			case RightArrow:
				input <- Right
			case LeftArrow:
				input <- Left
			}
		} else if n == 1 {
			switch buf[0] {
			case CtrlC:
				input <- Exit
				return nil
			case H:
				input <- Left
			case J:
				input <- Down
			case K:
				input <- Up
			case L:
				input <- Right
			case Space:
				input <- Aim
			case Escape:
				input <- Cancel
			case R:
				input <- Restart
			case U:
				input <- Undo
			case W:
				input <- Solve
				//default:
				//fmt.Printf("0x%02x", buf[0])
			}
		} else if n == 2 {
			fmt.Printf("0x%02x", buf[0])
			fmt.Printf("%02x", buf[1])
		}
	}
}
