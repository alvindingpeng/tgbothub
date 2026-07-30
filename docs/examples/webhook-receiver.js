// TelegramBotHub 事件订阅（Webhook）企业接入最小示例 — Node.js / Express
// 用法：TBH_SECRET=your-shared-secret node webhook-receiver.js
// 完整文档见平台 /docs/open-api.html
const express = require("express");
const crypto = require("crypto");

const SECRET = process.env.TBH_SECRET || "your-shared-secret";
const PORT = process.env.PORT || 9000;
const app = express();

// 关键：保留原始 body 字节用于 HMAC 验签
app.use(express.json({ verify: (req, _res, buf) => { req.rawBody = buf; } }));

function verifySignature(req) {
  const sig = req.get("X-Signature") || "";
  const expect = "sha256=" +
    crypto.createHmac("sha256", SECRET).update(req.rawBody).digest("hex");
  try {
    return sig.length === expect.length &&
      crypto.timingSafeEqual(Buffer.from(sig), Buffer.from(expect));
  } catch {
    return false;
  }
}

app.post("/tbh/webhook", (req, res) => {
  if (!verifySignature(req)) {
    return res.status(401).json({ error: "bad signature" });
  }

  const ev = req.body;
  switch (ev.event) {
    case "test":
      console.log("[测试事件] 联调成功", ev);
      break;
    case "member_join":
      console.log(`[入群] chat=${ev.chat_id} user=@${ev.user && ev.user.username}`);
      // TODO: 写入 CRM / 触发欢迎流程
      break;
    case "member_leave":
      console.log(`[退群] chat=${ev.chat_id} user=@${ev.user && ev.user.username}`);
      break;
    case "rule_matched":
      console.log(`[规则命中] ${ev.rule_name} -> ${ev.action_taken} (chat=${ev.chat_id})`);
      break;
    case "message":
      console.log(`[消息] chat=${ev.chat_id} text=${(ev.text || "").slice(0, 50)}`);
      break;
    default:
      console.log("[未知事件]", ev.event, ev);
  }
  res.json({ ok: true }); // 返回 2xx 即视为投递成功
});

app.listen(PORT, () => console.log(`TBH webhook receiver listening on :${PORT}`));
