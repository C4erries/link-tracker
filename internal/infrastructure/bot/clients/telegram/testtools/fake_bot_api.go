package testtools

import (
	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

type FakeBotAPI struct {
	GetUpdatesChanFn func(tgbotapi.UpdateConfig) tgbotapi.UpdatesChannel
	SendFn           func(tgbotapi.Chattable) (tgbotapi.Message, error)
	RequestFn        func(tgbotapi.Chattable) (*tgbotapi.APIResponse, error)
	StopFn           func()
}

func (f *FakeBotAPI) GetUpdatesChan(cfg tgbotapi.UpdateConfig) tgbotapi.UpdatesChannel {
	if f.GetUpdatesChanFn != nil {
		return f.GetUpdatesChanFn(cfg)
	}

	return nil
}

func (f *FakeBotAPI) Send(ch tgbotapi.Chattable) (tgbotapi.Message, error) {
	if f.SendFn != nil {
		return f.SendFn(ch)
	}

	return tgbotapi.Message{}, nil
}

func (f *FakeBotAPI) Request(ch tgbotapi.Chattable) (*tgbotapi.APIResponse, error) {
	if f.RequestFn != nil {
		return f.RequestFn(ch)
	}

	return &tgbotapi.APIResponse{Ok: true}, nil
}

func (f *FakeBotAPI) StopReceivingUpdates() {
	if f.StopFn != nil {
		f.StopFn()
	}
}
