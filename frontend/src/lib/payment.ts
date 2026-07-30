// 支付渠道元数据：管理后台配置 UI 与升级页共用。
// 每种渠道的字段按其服务商真实 API 凭证设计；实际收款/回调解析将在后续接入阶段实现。

export interface PaymentField {
  key: string;
  label: string;
  /** 密钥类字段：默认密码框展示，可切换显隐 */
  secret?: boolean;
  /** 必填项：未填写时启用会提示 */
  required?: boolean;
  placeholder?: string;
  hint?: string;
}

export interface PaymentProvider {
  channel: string;
  label: string;
  /** 一句话描述该渠道的接入方式 */
  desc: string;
  fields: PaymentField[];
  /** 该渠道回调的补充说明 */
  callbackHint: string;
}

export const PAYMENT_PROVIDERS: PaymentProvider[] = [
  {
    channel: 'alipay',
    label: '支付宝',
    desc: '支付宝开放平台（电脑网站 / 手机网站 / APP 支付）。',
    fields: [
      { key: 'app_id', label: '应用ID (AppID)', required: true, placeholder: '2021xxxxxxxxxxxx' },
      { key: 'app_private_key', label: '应用私钥 (RSA2)', secret: true, required: true, hint: '应用公钥证书对应的应用私钥，需保留换行。' },
      { key: 'alipay_public_key', label: '支付宝公钥', secret: true, required: true, hint: '开放平台「支付宝公钥」，用于异步通知验签。' },
      { key: 'gateway', label: '网关地址', placeholder: 'https://openapi.alipay.com/gateway.do', hint: '沙箱环境为 https://openapi.alipaydev.com/gateway.do' },
      { key: 'webhook_secret', label: '异步通知签名密钥', secret: true, hint: '用于校验 /callback/alipay 通知的 HMAC 密钥（建议配置）。' },
    ],
    callbackHint: '支付宝异步通知 POST 到 /api/payment/callback/alipay，需在开放平台配置通知地址。',
  },
  {
    channel: 'wechat',
    label: '微信支付',
    desc: '微信支付商户平台（JSAPI / Native / H5 支付）。',
    fields: [
      { key: 'app_id', label: '公众号 / 小程序 AppID', required: true, placeholder: 'wxxxxxxxxxxxxxxxx' },
      { key: 'mch_id', label: '商户号 (MchID)', required: true, placeholder: '190000xxxx' },
      { key: 'api_key', label: 'APIv2 密钥', secret: true, required: true, hint: '商户平台「APIv2 密钥」。' },
      { key: 'api_v3_key', label: 'APIv3 密钥', secret: true, hint: '商户平台「APIv3 密钥」（32 位）。' },
      { key: 'apiclient_key', label: '证书私钥 (apiclient_key.pem)', secret: true, hint: '商户证书私钥文件内容。' },
      { key: 'webhook_secret', label: '支付通知签名密钥', secret: true, hint: '用于校验 /callback/wechat 通知。' },
    ],
    callbackHint: '微信支付结果通知 POST 到 /api/payment/callback/wechat，需在商户平台配置 APIv2/ApiV3 密钥。',
  },
  {
    channel: 'creditcard',
    label: '信用卡 (Stripe)',
    desc: '通过 Stripe 等收单机构接入信用卡 / 借记卡支付。',
    fields: [
      { key: 'api_key', label: 'Secret Key', secret: true, required: true, placeholder: 'sk_live_xxx', hint: '服务端密钥，切勿暴露到前端。' },
      { key: 'publishable_key', label: 'Publishable Key', placeholder: 'pk_live_xxx', hint: '前端可安全使用的公开密钥。' },
      { key: 'webhook_secret', label: 'Webhook Signing Secret', secret: true, hint: 'Stripe Webhook 签名密钥（whsec_xxx）。' },
    ],
    callbackHint: 'Stripe Webhook 事件 POST 到 /api/payment/callback/creditcard，携带 Stripe-Signature 头。',
  },
  {
    channel: 'paypal',
    label: 'PayPal',
    desc: 'PayPal 在线支付（国际信用卡 / 账户余额）。',
    fields: [
      { key: 'client_id', label: 'Client ID', required: true, placeholder: 'AbC1xxxxxxxx' },
      { key: 'client_secret', label: 'Client Secret', secret: true, required: true, hint: 'PayPal 应用密钥。' },
      { key: 'mode', label: '运行模式', placeholder: 'sandbox 或 live', hint: 'sandbox 为沙箱测试，live 为生产环境。' },
      { key: 'webhook_id', label: 'Webhook ID', hint: 'PayPal Webhook 的 ID，用于事件校验。' },
    ],
    callbackHint: 'PayPal Webhook 事件 POST 到 /api/payment/callback/paypal。',
  },
];

export const paymentChannelLabel = (ch: string): string =>
  PAYMENT_PROVIDERS.find((p) => p.channel === ch)?.label || ch;
