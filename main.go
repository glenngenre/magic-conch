package main

import (
	"fmt"
	"log"
	"math/rand"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/bwmarrin/discordgo"
	"github.com/joho/godotenv"
)

var (
    gifPath  string 
    fontPath string
    token string
)

var answers = []string{
	"OO",
	"HINDI",
	"BAKA NEXT TIME",
	"PWEDE RIN",
	"HINDI KO ALAM",
	"TANONG MO ULIT HAHAH",
	"OMZIM",
	"GAGO HINDI",
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func escapeFfmpegText(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `'`, `'\''`)
	s = strings.ReplaceAll(s, `:`, `\:`)
	return s
}

func buildDrawtext(text, yExpr, font string, fontSize, borderWidth int) string {
	return fmt.Sprintf(
		"drawtext=text='%s':fontfile='%s':fontcolor=white:fontsize=%d:x=(w-text_w)/2:y=%s:borderw=%d:bordercolor=black",
		escapeFfmpegText(text), font, fontSize, yExpr, borderWidth,
	)
}

func generateGIF(question, answer string) (string, error) {
	const (
		qEnd        = 30
		aStart      = 52
		fontSize    = 40
		borderWidth = 2
	)

	words := strings.Fields(strings.ToUpper(question))
	half := len(words) / 2
	topQ := strings.Join(words[:half], " ")
	botQ := strings.Join(words[half:], " ")
	if len(words) == 1 {
		topQ = words[0]
		botQ = ""
	}

	outFile := filepath.Join(os.TempDir(), fmt.Sprintf("conch_%d.gif", time.Now().UnixNano()))

	var filters []string

	enableQ := fmt.Sprintf("between(n\\,%d\\,%d)", 0, qEnd)
	if topQ != "" {
		dt := buildDrawtext(topQ, "15", fontPath, fontSize, borderWidth)
		filters = append(filters, dt+fmt.Sprintf(":enable='%s'", enableQ))
	}
	if botQ != "" {
		dt := buildDrawtext(botQ, "h-text_h-15", fontPath, fontSize, borderWidth)
		filters = append(filters, dt+fmt.Sprintf(":enable='%s'", enableQ))
	}

	enableA := fmt.Sprintf("between(n\\,%d\\,9999)", aStart)
	dtA := buildDrawtext(answer, "h-text_h-15", fontPath, fontSize, borderWidth)
	filters = append(filters, dtA+fmt.Sprintf(":enable='%s'", enableA))

	filters = append(filters,
		"split[s0][s1];[s0]palettegen=max_colors=128[p];[s1][p]paletteuse=dither=bayer:bayer_scale=5",
	)

	args := []string{
		"-i", gifPath,
		"-vf", strings.Join(filters, ","),
		"-y", outFile,
	}

	cmd := exec.Command("ffmpeg", args...)
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("ffmpeg: %w", err)
	}
	return outFile, nil
}

func onMessage(s *discordgo.Session, m *discordgo.MessageCreate) {

	if m.Author.ID == s.State.User.ID {
		return
	}

	mentioned := false
	for _, u := range m.Mentions {
		if u.ID == s.State.User.ID {
			mentioned = true
			break
		}
	}
	if !mentioned {
		return
	}

	content := strings.TrimSpace(m.Content)
	for _, u := range m.Mentions {
		content = strings.ReplaceAll(content, "<@"+u.ID+">", "")
		content = strings.ReplaceAll(content, "<@!"+u.ID+">", "")
	}
	question := strings.TrimSpace(content)

	if question == "" {
		s.ChannelMessageSend(m.ChannelID, "You must ask the Magic Conch a question!")
		return
	}

	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	answer := answers[rng.Intn(len(answers))]

	log.Printf("[conch] #%s %s asked: %q -> %s", m.ChannelID, m.Author.Username, question, answer)

	s.ChannelTyping(m.ChannelID)

	outPath, err := generateGIF(question, answer)
	if err != nil {
		log.Printf("GIF generation failed: %v", err)
		s.ChannelMessageSend(m.ChannelID, "The Magic Conch is unavailable right now.")
		return
	}
	defer os.Remove(outPath)

	f, err := os.Open(outPath)
	if err != nil {
		log.Printf("Failed to open output GIF: %v", err)
		s.ChannelMessageSend(m.ChannelID, "The Magic Conch is unavailable right now.")
		return
	}
	defer f.Close()

	s.ChannelFileSend(m.ChannelID, "conch.gif", f)
}

func main() {
    if err := godotenv.Load(); err != nil {
        log.Println("No .env file found (using system env)")
    }

    token = getEnv("DISCORD_TOKEN", "")
    gifPath  = getEnv("CONCH_GIF", "assets/conch.gif")
    fontPath = getEnv("CONCH_FONT", "assets/impact.ttf")

	dg, err := discordgo.New("Bot " + token)
	if err != nil {
		log.Fatalf("Error creating Discord session: %v", err)
	}

	dg.Identify.Intents = discordgo.IntentsGuildMessages | discordgo.IntentDirectMessages
	dg.AddHandler(onMessage)

	if err := dg.Open(); err != nil {
		log.Fatalf("Error opening connection: %v", err)
	}
	defer dg.Close()

	log.Println("Magic Conch bot is running. Mention it with a question. CTRL+C to exit.")

	sc := make(chan os.Signal, 1)
	signal.Notify(sc, syscall.SIGINT, syscall.SIGTERM, os.Interrupt)
	<-sc
}
