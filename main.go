package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"log"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

const (
	EV_KEY        = 0x01
	EV_ABS        = 0x03
	EV_SYN        = 0x00
	UI_DEV_CREATE = 0x5501
	UI_SET_EVBIT  = 0x40045564
	UI_SET_KEYBIT = 0x40045565

	ABS_Z = 0x02 // Whammy axis

	KEY_1         = 2
	KEY_2         = 3
	KEY_3         = 4
	KEY_4         = 5
	KEY_5         = 6
	KEY_SPACE     = 57
	KEY_LEFTCTRL  = 29
	KEY_Z         = 44
	KEY_X         = 45
	KEY_BACKSPACE = 14
)

type inputEvent struct {
	Time  syscall.Timeval
	Type  uint16
	Code  uint16
	Value int32
}

type uinputUserDev struct {
	Name         [80]byte
	ID           inputID
	FFEffectsMax uint32
	Absmax       [64]int32
	Absmin       [64]int32
	Absfuzz      [64]int32
	Absflat      [64]int32
}

type inputID struct {
	Bustype uint16
	Vendor  uint16
	Product uint16
	Version uint16
}

var buttonMap = map[uint16]struct {
	KeyCode int
	Name    string
}{
	304: {KEY_1, "Green"},
	305: {KEY_2, "Red"},
	306: {KEY_3, "Yellow"},
	307: {KEY_4, "Blue"},
	308: {KEY_5, "Orange"},
	312: {KEY_Z, "Strum Up"},
	309: {KEY_X, "Strum Down"},
	311: {KEY_SPACE, "Star Power"},
	310: {KEY_BACKSPACE, "Backspace"},
}

func main() {
	device := getEvent()
	fmt.Println("🎸 Leyendo eventos desde", device)

	f, err := os.Open(device)
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()

	uinput, err := os.OpenFile("/dev/uinput", os.O_WRONLY|os.O_TRUNC, 0660)
	if err != nil {
		log.Fatal("❌ No se puede abrir /dev/uinput. Ejecuta con sudo o carga el módulo uinput.")
	}
	defer uinput.Close()

	// Configure virtual device
	syscall.Syscall(syscall.SYS_IOCTL, uinput.Fd(), UI_SET_EVBIT, uintptr(EV_KEY))
	for _, key := range []int{KEY_1, KEY_2, KEY_3, KEY_4, KEY_5, KEY_SPACE, KEY_LEFTCTRL, KEY_Z, KEY_X, KEY_BACKSPACE} {
		syscall.Syscall(syscall.SYS_IOCTL, uinput.Fd(), UI_SET_KEYBIT, uintptr(key))
	}

	var uidev uinputUserDev
	copy(uidev.Name[:], []byte("GuitarHero Keyboard"))
	uidev.ID.Bustype = 0x03
	uidev.ID.Vendor = 0x1234
	uidev.ID.Product = 0x5678
	uidev.ID.Version = 1

	binary.Write(uinput, binary.LittleEndian, uidev)
	syscall.Syscall(syscall.SYS_IOCTL, uinput.Fd(), UI_DEV_CREATE, 0)

	fmt.Println("✅ Dispositivo virtual creado: GuitarHero Keyboard")
	fmt.Println("Presiona Ctrl+C para salir...")

	// Whammy configuration (based on observed 0–19500 range)
	whammyActive := false
	whammyOnThreshold := int32(6000)  // activates when pushed about 30%
	whammyOffThreshold := int32(4000) // releases when below this

	eventSize := int(binary.Size(inputEvent{}))
	buf := make([]byte, eventSize*64) // buffer for batching

	for {
		n, err := f.Read(buf)
		if err != nil {
			log.Fatal(err)
		}

		for i := 0; i+eventSize <= n; i += eventSize {
			var ev inputEvent
			binary.Read(bytes.NewReader(buf[i:i+eventSize]), binary.LittleEndian, &ev)

			start := time.Now() // timestamp before handling

			// Handle buttons
			if ev.Type == EV_KEY {
				if info, ok := buttonMap[ev.Code]; ok {
					sendKey(uinput, info.KeyCode, ev.Value)
				}
			}

			// Handle whammy
			if ev.Type == EV_ABS && ev.Code == ABS_Z {
				if ev.Value > whammyOnThreshold && !whammyActive {
					sendKey(uinput, KEY_LEFTCTRL, 1)
					whammyActive = true
				} else if ev.Value < whammyOffThreshold && whammyActive {
					sendKey(uinput, KEY_LEFTCTRL, 0)
					whammyActive = false
				}
			}

			elapsed := time.Since(start)
			if elapsed > time.Microsecond {
				fmt.Printf("⚡ Latencia procesamiento: %d µs\n", elapsed.Microseconds())
			}
		}
	}
}

// sendKey writes key events to uinput with batching
func sendKey(uinput *os.File, code int, value int32) {
	events := []inputEvent{
		{Type: EV_KEY, Code: uint16(code), Value: value},
		{Type: EV_SYN, Code: 0, Value: 0},
	}
	buf := new(bytes.Buffer)
	for _, ev := range events {
		binary.Write(buf, binary.LittleEndian, ev)
	}
	uinput.Write(buf.Bytes())
}

func getEvent() string {
	cmd := exec.Command("sh", "-c", `echo /dev/input/$(grep -i "raphnet" -rl /sys/class/input/event*/device/name | sed 's/.*\(event[0-9]\+\).*/\1/')`)
	out, err := cmd.Output()
	if err != nil {
		log.Fatal("No se detectó la guitarra:", err)
	}
	return strings.TrimSpace(string(out))
}
