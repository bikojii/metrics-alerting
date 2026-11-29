package main

import (
	"encoding/binary"
	"math"
)

type track struct {
	File     string
	Title    string
	Style    string
	Duration int
	beat     float64
	notes    []float64
}

var playlist = []track{
	{"track.wav", "После полуночи", "Ambient", 24, .75, []float64{130.81, 164.81, 196, 261.63, 196, 164.81, 146.83, 130.81}},
	{"city.wav", "Огни города", "Synth", 20, .42, []float64{110, 130.81, 164.81, 220, 246.94, 220, 164.81, 146.83}},
	{"orbit.wav", "Тихая орбита", "Downtempo", 28, .64, []float64{98, 146.83, 174.61, 220, 196, 174.61, 146.83, 130.81}},
}

func makeTrack(track track) []byte {
	const rate = 22050
	samples := rate * track.Duration
	size := samples * 2
	data := make([]byte, 44+size)
	copy(data, "RIFF")
	binary.LittleEndian.PutUint32(data[4:], uint32(36+size))
	copy(data[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(data[16:], 16)
	binary.LittleEndian.PutUint16(data[20:], 1)
	binary.LittleEndian.PutUint16(data[22:], 1)
	binary.LittleEndian.PutUint32(data[24:], rate)
	binary.LittleEndian.PutUint32(data[28:], rate*2)
	binary.LittleEndian.PutUint16(data[32:], 2)
	binary.LittleEndian.PutUint16(data[34:], 16)
	copy(data[36:], "data")
	binary.LittleEndian.PutUint32(data[40:], uint32(size))
	for i := range samples {
		t := float64(i) / rate
		position := math.Mod(t, track.beat)
		note := track.notes[int(t/track.beat)%len(track.notes)]
		envelope := math.Min(1, 3*math.Min(t, float64(track.Duration)-t))
		attack := math.Min(1, position*45) * math.Min(1, (track.beat-position)*16)
		melody := math.Sin(2*math.Pi*note*position) + .25*math.Sin(4*math.Pi*note*position)
		bass := .32 * math.Sin(math.Pi*track.notes[0]*t)
		pulse := .15 * math.Sin(2*math.Pi*48*position) * math.Exp(-position*17)
		sample := int16(4700 * envelope * (melody*attack*math.Exp(-position*2) + bass + pulse))
		binary.LittleEndian.PutUint16(data[44+i*2:], uint16(sample))
	}
	return data
}
