package run

func Execute() {}

func AsyncNotify() {}

func SyncExecute() {}

func NotifyÉquipe() {}

func Publish() {}

type WebhookClient struct{}

func Webhook() WebhookClient {
	return WebhookClient{}
}

func (WebhookClient) Publish() {}

func PublishV1() {}
