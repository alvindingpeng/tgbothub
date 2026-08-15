// 支付渠道元数据：管理后台配置 UI 与升级页共用。
// 说明：所有展示文案（渠道名 / 描述 / 字段标签 / 提示 / 回调说明）均已抽离到语言包，
// 这里只保留结构与 messages key，实现「配置结构」与「多语言文案」解耦。
// 对应 messages 路径：payment.channel.<channel> / payment.desc.<channel>
//                     payment.field.<channel>.<key>.label|hint / payment.callbackHint.<channel>

export interface PaymentField {
  key: string;
  /** 密钥类字段：默认密码框展示，可切换显隐 */
  secret?: boolean;
  /** 必填项：未填写时启用会提示 */
  required?: boolean;
  placeholder?: string;
  /** 是否存在补充说明（对应 payment.field.<channel>.<key>.hint） */
  hint?: boolean;
}

export interface PaymentProvider {
  channel: string;
  fields: PaymentField[];
}

export const PAYMENT_PROVIDERS: PaymentProvider[] = [
  {
    channel: 'alipay',
    fields: [
      { key: 'app_id', required: true, placeholder: '2021xxxxxxxxxxxx' },
      { key: 'app_private_key', secret: true, required: true, hint: true },
      { key: 'alipay_public_key', secret: true, required: true, hint: true },
      { key: 'gateway', placeholder: 'https://openapi.alipay.com/gateway.do', hint: true },
      { key: 'webhook_secret', secret: true, hint: true },
    ],
  },
  {
    channel: 'wechat',
    fields: [
      { key: 'app_id', required: true, placeholder: 'wxxxxxxxxxxxxxxxx' },
      { key: 'mch_id', required: true, placeholder: '190000xxxx' },
      { key: 'api_key', secret: true, required: true, hint: true },
      { key: 'api_v3_key', secret: true, hint: true },
      { key: 'apiclient_key', secret: true, hint: true },
      { key: 'webhook_secret', secret: true, hint: true },
    ],
  },
  {
    channel: 'creditcard',
    fields: [
      { key: 'api_key', secret: true, required: true, placeholder: 'sk_live_xxx', hint: true },
      { key: 'publishable_key', placeholder: 'pk_live_xxx', hint: true },
      { key: 'webhook_secret', secret: true, required: true, hint: true },
      { key: 'success_url', required: true, placeholder: 'https://telegrambothub.com/upgrade?payment=success' },
      { key: 'cancel_url', required: true, placeholder: 'https://telegrambothub.com/upgrade?payment=cancelled' },
    ],
  },
  {
    channel: 'paypal',
    fields: [
      { key: 'client_id', required: true, placeholder: 'AbC1xxxxxxxx' },
      { key: 'client_secret', secret: true, required: true, hint: true },
      { key: 'mode', placeholder: 'sandbox / live', hint: true },
      { key: 'webhook_id', hint: true },
    ],
  },
];

export const PAYMENT_CHANNELS = PAYMENT_PROVIDERS.map((p) => p.channel);

export const findProvider = (ch: string): PaymentProvider | undefined =>
  PAYMENT_PROVIDERS.find((p) => p.channel === ch);
