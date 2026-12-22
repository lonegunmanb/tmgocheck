package notifyconsumer

import "example.com/app/layerdagtest/notify"

func Run() {
	notify.PublishV1()
	notify.PublishV2()
}
