package skills

import (
	"context"
	"fmt"
	"strings"

	commercecore "github.com/telegrambothub/backend/internal/commerce"
	telebot "gopkg.in/telebot.v3"
)

type Commerce struct{}

func (s *Commerce) Manifest() SkillManifest {
	return SkillManifest{ID: "commerce", Name: "群内商城", NameEn: "Bot Commerce", Description: "商品分类、在线支付、提货码与数字商品自动交付", DescriptionEn: "Catalog, checkout, pickup codes and digital delivery", Category: "engagement", Icon: "shopping-cart", Tier: "pro", MinPlan: "pro", Version: "1.0.0", ConfigSchema: []ConfigField{{Key: "shop_notice", Label: "购买须知", Type: "textarea", Default: "数字商品支付后自动生成提货码，售出后请妥善保管。"}}}
}
func (s *Commerce) Priority() int { return 5 }
func (s *Commerce) Commands() []SkillCommand {
	return []SkillCommand{
		{Name: "shop", Description: "浏览商城商品", Usage: "/shop", Handler: s.shop},
		{Name: "buy", Description: "购买指定商品", Usage: "/buy <商品ID>", Handler: s.buy},
		{Name: "orders", Description: "查看我的商城订单", Usage: "/orders", Handler: s.orders},
		{Name: "redeem", Description: "使用提货码提取商品（请私聊机器人）", Usage: "/redeem <提货码>", Handler: s.redeem},
	}
}
func (s *Commerce) HandleMessage(SkillContext, *telebot.Message) error     { return nil }
func (s *Commerce) HandleCallback(SkillContext, *telebot.Callback) error   { return nil }
func (s *Commerce) HandleMemberJoin(SkillContext, *telebot.Message) error  { return nil }
func (s *Commerce) HandleMemberLeave(SkillContext, *telebot.Message) error { return nil }

func commerceService(c telebot.Context) (commercecore.Service, SkillContext, bool) {
	ctx := getSkillCtx(c)
	if ctx.DB == nil || c.Message() == nil || c.Message().Sender == nil {
		return commercecore.Service{}, ctx, false
	}
	return commercecore.Service{DB: ctx.DB}, ctx, true
}
func (s *Commerce) shop(c telebot.Context) error {
	svc, ctx, ok := commerceService(c)
	if !ok {
		return c.Reply("⚠️ 商城服务暂不可用")
	}
	if c.Chat().Type == telebot.ChatPrivate {
		return c.Reply("请在已启用商城技能的群组中使用 /shop 浏览商品。")
	}
	items, err := svc.Products(context.Background(), ctx.BotID, ctx.ChatID)
	if err != nil {
		return c.Reply("⚠️ 加载商品失败")
	}
	if len(items) == 0 {
		return c.Reply("商城暂时没有在售商品。")
	}
	var b strings.Builder
	b.WriteString("🛒 商品商城\n\n")
	category := ""
	for _, p := range items {
		if p.Category != category {
			category = p.Category
			if category != "" {
				fmt.Fprintf(&b, "【%s】\n", category)
			}
		}
		fmt.Fprintf(&b, "• %s — %.2f %s\n  库存：%d\n  /buy %s\n", p.Name, p.Price, p.Currency, p.Stock, p.ID)
	}
	if notice, _ := ctx.Config["shop_notice"].(string); notice != "" {
		fmt.Fprintf(&b, "\n购买须知：%s", notice)
	}
	return c.Reply(b.String())
}
func (s *Commerce) buy(c telebot.Context) error {
	svc, ctx, ok := commerceService(c)
	if !ok {
		return c.Reply("⚠️ 商城服务暂不可用")
	}
	if c.Chat().Type == telebot.ChatPrivate {
		return c.Reply("请在商城所属群组中选择商品并下单。")
	}
	parts := strings.Fields(c.Message().Text)
	if len(parts) != 2 {
		return c.Reply("用法：/buy <商品ID>")
	}
	key, _ := c.Get("telegram_callback_id").(string)
	if key != "" {
		key = "callback:" + key
	} else if c.Message().ID > 0 {
		key = fmt.Sprintf("message:%d", c.Message().ID)
	}
	o, err := svc.CreateOrder(context.Background(), ctx.BotID, ctx.ChatID, c.Message().Sender.ID, c.Message().Sender.Username, parts[1], key)
	if err != nil {
		return c.Reply("⚠️ " + err.Error())
	}
	url, err := svc.CreateStripeCheckout(context.Background(), o)
	if err != nil {
		return c.Reply("⚠️ " + err.Error())
	}
	return c.Reply(fmt.Sprintf("订单：%s\n商品：%s\n金额：%.2f %s\n\n请在 15 分钟内完成支付：\n%s\n\n支付后使用 /orders 获取提货码。", o.Number, o.ProductName, o.Amount, o.Currency, url))
}
func (s *Commerce) orders(c telebot.Context) error {
	svc, ctx, ok := commerceService(c)
	if !ok {
		return c.Reply("⚠️ 商城服务暂不可用")
	}
	if c.Chat().Type != telebot.ChatPrivate {
		return c.Reply("为保护订单和提货码，请私聊机器人使用 /orders。")
	}
	orders, err := svc.Orders(context.Background(), ctx.BotID, c.Message().Sender.ID)
	if err != nil {
		return c.Reply("⚠️ 查询订单失败")
	}
	if len(orders) == 0 {
		return c.Reply("你还没有商城订单。")
	}
	var b strings.Builder
	b.WriteString("📦 我的订单\n")
	for _, o := range orders {
		fmt.Fprintf(&b, "\n%s\n%s · %.2f %s\n状态：%s / %s\n", o.Number, o.ProductName, o.Amount, o.Currency, o.Status, o.DeliveryStatus)
		if o.Status == "pending" && o.CheckoutURL != "" {
			fmt.Fprintf(&b, "支付链接：%s\n", o.CheckoutURL)
		}
		if o.Status == "completed" {
			if code, e := svc.PickupCode(context.Background(), ctx.BotID, o.ID, c.Message().Sender.ID); e == nil {
				fmt.Fprintf(&b, "提货码：%s\n请私聊机器人发送 /redeem %s\n", code, code)
			}
		}
	}
	return c.Reply(b.String())
}
func (s *Commerce) redeem(c telebot.Context) error {
	svc, ctx, ok := commerceService(c)
	if !ok {
		return c.Reply("⚠️ 商城服务暂不可用")
	}
	if c.Chat().Type != telebot.ChatPrivate {
		return c.Reply("为保护商品内容，请私聊机器人使用 /redeem。")
	}
	parts := strings.Fields(c.Message().Text)
	if len(parts) != 2 {
		return c.Reply("用法：/redeem <提货码>")
	}
	attempted := false
	err := svc.Redeem(context.Background(), ctx.BotID, c.Message().Sender.ID, parts[1], func(secret string) error {
		attempted = true
		return c.Reply("✅ 提取成功\n\n商品内容：\n" + secret + "\n\n该提货码已失效，请立即妥善保存。")
	})
	if err != nil && !attempted {
		return c.Reply("⚠️ 提货码无效、已使用、已过期或服务暂不可用。")
	}
	return err
}
