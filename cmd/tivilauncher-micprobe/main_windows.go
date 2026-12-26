// Command tivilauncher-micprobe tells whether the microphone of the remote can
// be used. Its messages are for the user, hence in French.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"tivilauncher/internal/remotemic"
	"tivilauncher/internal/voice"
)

func main() {
	record := flag.Bool("record", false, "essayer le micro : écoute la télécommande et enregistre votre voix")
	out := flag.String("out", ".", "dossier du rapport et des enregistrements")
	flag.Parse()

	r := &report{}
	r.say("Micro de la télécommande, %s", time.Now().Format("2006-01-02 15:04:05"))
	found := inspect(r)
	if !*record {
		if found {
			r.say("\nRien n'a été envoyé à la télécommande. Pour essayer le micro :")
			r.say("  tivilauncher-micprobe --record")
		}
		return
	}
	if !found {
		os.Exit(1)
	}
	name := filepath.Join(*out, "micro-"+time.Now().Format("20060102-150405"))
	ok := try(r, name)
	if err := os.WriteFile(name+".txt", []byte(r.text.String()), 0o600); err != nil {
		fmt.Println("Le rapport n'a pas pu être écrit :", err)
		os.Exit(1)
	}
	fmt.Printf("\nRapport : %s.txt\n", name)
	if !ok {
		os.Exit(1)
	}
}

// report keeps what is shown, and details that are not.
type report struct{ text strings.Builder }

func (r *report) say(format string, args ...any) {
	fmt.Printf(format+"\n", args...)
	r.note(format, args...)
}

func (r *report) note(format string, args ...any) {
	fmt.Fprintf(&r.text, format+"\r\n", args...)
}

// inspect lists the services and tells whether one is the microphone.
func inspect(r *report) bool {
	services, err := remotemic.Inspect()
	if err != nil {
		r.say("Windows ne donne pas la liste des appareils Bluetooth : %v", err)
		return false
	}
	if len(services) == 0 {
		r.say("Aucune télécommande Xiaomi trouvée. Vérifiez dans Paramètres > Bluetooth qu'elle est")
		r.say("associée, appuyez sur une de ses touches, puis relancez ce programme.")
		return false
	}
	r.say("\nServices de la télécommande :")
	found := false
	for _, s := range services {
		note := ""
		if s.Voice {
			found, note = true, "   <- le micro (ATVV)"
		}
		r.say("  %s%s", s.UUID, note)
		if s.Err != nil {
			r.say("      réservé par Windows ou illisible : %v", s.Err)
		}
		for _, c := range s.Characteristics {
			r.say("      %s  %s", c.UUID, c.Properties)
		}
	}
	if found {
		r.say("\nLa télécommande annonce un micro que TiviLauncher sait lire.")
	} else {
		r.say("\nLa télécommande n'annonce pas de micro connu : TiviLauncher utilisera celui du PC.")
	}
	return found
}

// try records twice: once connected before the button is pressed, once after,
// as the launcher does. Some remotes only answer the first way.
func try(r *report, name string) bool {
	in := bufio.NewReader(os.Stdin)
	enter := func() { _, _ = in.ReadString('\n') }

	r.say("\nL'essai enregistre votre voix dans un fichier, sur ce PC seulement.")
	r.say("Quittez d'abord TiviLauncher, qui réagit aussi à la télécommande.")
	r.say("\nEssai 1 sur 2. Appuyez sur Entrée au clavier, attendez « Parlez », puis maintenez la")
	r.say("touche micro de la télécommande en parlant quelques secondes, et relâchez-la.")
	enter()
	first := listen(r, name+"-1.wav", 20*time.Second)

	r.say("\nEssai 2 sur 2. Maintenez la touche micro et, sans la relâcher, appuyez sur Entrée au")
	r.say("clavier. Parlez quelques secondes, puis relâchez la touche micro.")
	enter()
	second := listen(r, name+"-2.wav", 0)

	r.say("\nRésultat :")
	switch {
	case second:
		r.say("  le micro de la télécommande fonctionne comme TiviLauncher l'utilise.")
	case first:
		r.say("  le micro fonctionne, mais seulement si le PC l'écoute avant l'appui. TiviLauncher")
		r.say("  doit être adapté : envoyez le rapport.")
	default:
		r.say("  pas de son de la télécommande : TiviLauncher utilisera le micro du PC.")
	}
	if first || second {
		r.say("Écoutez les fichiers .wav : votre voix doit être claire, ni lente, ni hachée.")
	}
	return first || second
}

const (
	longest     = 15 * time.Second
	shownFrames = 5 // the others are only counted, their content is the voice
)

func listen(r *report, file string, waitPress time.Duration) bool {
	ctx, cancel := context.WithTimeout(context.Background(), waitPress+longest)
	defer cancel()
	began := time.Now()
	frames, ready := 0, false
	lengths := map[int]int{}
	source := &remotemic.Source{WaitPress: waitPress, Trace: func(kind string, data []byte) {
		at := time.Since(began).Milliseconds()
		if kind != "audio" {
			r.note("  %6d ms  %-7s  % x", at, kind, data)
			if kind == "control" && !ready && waitPress > 0 {
				ready = true // connected: it answered the first message
				fmt.Println("Parlez, touche micro maintenue.")
			}
			return
		}
		frames++
		lengths[len(data)]++
		if frames <= shownFrames {
			r.note("  %6d ms  %-7s  % x", at, kind, data)
		}
	}}
	var sound []int16
	err := source.Record(ctx, func(samples []int16) { sound = append(sound, samples...) })
	r.note("  %d trames, longueurs en octets : %v", frames, lengths)
	switch {
	case errors.Is(err, remotemic.ErrAbsent):
		r.say("La télécommande n'est plus joignable.")
	case err != nil:
		r.say("La télécommande n'a pas donné de son : %v", err)
	}
	if len(sound) == 0 {
		return false
	}
	if err := os.WriteFile(file, voice.WAV(sound), 0o600); err != nil {
		r.say("L'enregistrement n'a pas pu être écrit : %v", err)
		return false
	}
	r.say("%.1f s de son enregistrées : %s", float64(len(sound))/voice.Rate, file)
	return err == nil
}
