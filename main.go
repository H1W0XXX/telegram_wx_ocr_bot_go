package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	_ "image/jpeg"
	"image/png"
	"io"
	"log"
	"net/http"
	"strings"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

const (
	// 从环境变量读取，或者直接写在这里
	telegramToken = "123456789:AAHjGdX7KEXAMPLEuMR4Hh3yJz3rOz6wZxw"
	ocrAPIURL     = "http://127.0.0.1:1234/ocr"
)

// OCRResponse 定义了 OCR 接口的响应结构
type OCRResponse struct {
	Result struct {
		ErrCode     int     `json:"errcode"`
		Width       float64 `json:"width"`
		Height      float64 `json:"height"`
		ImgPath     string  `json:"imgpath"`
		OCRResponse []struct {
			Bottom float64 `json:"bottom"`
			Left   float64 `json:"left"`
			Rate   float64 `json:"rate"`
			Right  float64 `json:"right"`
			Text   string  `json:"text"`
			Top    float64 `json:"top"`
		} `json:"ocr_response"`
	} `json:"result"`
}

func main() {
	bot, err := tgbotapi.NewBotAPI(telegramToken)
	if err != nil {
		log.Fatalf("初始化 Bot 失败：%v", err)
	}

	u := tgbotapi.NewUpdate(0)
	u.Timeout = 60

	updates := bot.GetUpdatesChan(u)
	for update := range updates {
		if update.Message == nil || !update.Message.IsCommand() {
			continue
		}

		switch update.Message.Command() {
		case "ocr":
			handleOCR(bot, update.Message)
		default:
			// 其他命令
		}
	}
}

func handleOCR(bot *tgbotapi.BotAPI, msg *tgbotapi.Message) {
	// 必须是回复一条消息
	if msg.ReplyToMessage == nil {
		bot.Send(tgbotapi.NewMessage(msg.Chat.ID, "请在要 OCR 的图片消息上回复并发送 /ocr"))
		return
	}

	// 检查是否有照片
	photos := msg.ReplyToMessage.Photo
	if len(photos) == 0 {
		bot.Send(tgbotapi.NewMessage(msg.Chat.ID, "回复的消息中没有图片"))
		return
	}
	// 取最高分辨率的那个
	fileID := photos[len(photos)-1].FileID

	// 获取文件信息
	file, err := bot.GetFile(tgbotapi.FileConfig{FileID: fileID})
	if err != nil {
		bot.Send(tgbotapi.NewMessage(msg.Chat.ID, "获取文件失败："+err.Error()))
		return
	}

	// 下载文件
	url := file.Link(bot.Token)
	resp, err := http.Get(url)
	if err != nil {
		bot.Send(tgbotapi.NewMessage(msg.Chat.ID, "下载文件失败："+err.Error()))
		return
	}
	defer resp.Body.Close()

	// 解码为 image.Image
	img, _, err := image.Decode(resp.Body)
	if err != nil {
		bot.Send(tgbotapi.NewMessage(msg.Chat.ID, "解码图片失败："+err.Error()))
		return
	}

	// 重新编码为 PNG
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		bot.Send(tgbotapi.NewMessage(msg.Chat.ID, "PNG 编码失败："+err.Error()))
		return
	}

	// Base64 编码
	b64 := base64.StdEncoding.EncodeToString(buf.Bytes())

	// 构造请求体
	payload := map[string]string{"image": b64}
	bodyBytes, _ := json.Marshal(payload)
	ocrResp, err := http.Post(ocrAPIURL, "application/json", bytes.NewReader(bodyBytes))
	if err != nil {
		bot.Send(tgbotapi.NewMessage(msg.Chat.ID, "调用 OCR 接口失败："+err.Error()))
		return
	}
	defer ocrResp.Body.Close()

	// 解析 JSON
	respBytes, _ := io.ReadAll(ocrResp.Body)
	var result OCRResponse
	if err := json.Unmarshal(respBytes, &result); err != nil {
		bot.Send(tgbotapi.NewMessage(msg.Chat.ID, "解析 OCR 返回失败："+err.Error()))
		return
	}
	if result.Result.ErrCode != 0 {
		bot.Send(tgbotapi.NewMessage(msg.Chat.ID, fmt.Sprintf("OCR 接口返回错误码 %d", result.Result.ErrCode)))
		return
	}

	// 拼接所有识别到的文本
	var texts []string
	for _, item := range result.Result.OCRResponse {
		texts = append(texts, item.Text)
	}
	replyText := strings.Join(texts, "\n")
	if replyText == "" {
		replyText = "未识别到任何文字"
	}

	// 回复到原始图片消息
	reply := tgbotapi.NewMessage(msg.Chat.ID, replyText)
	reply.ReplyToMessageID = msg.ReplyToMessage.MessageID
	bot.Send(reply)
}

// export GOOS=linux
// export GOARCH=amd64
// export CGO_ENABLED=0
// CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -gcflags="all=-trimpath=${PWD}" -asmflags="all=-trimpath=${PWD}"  -o tg-ocr-linux-amd64
