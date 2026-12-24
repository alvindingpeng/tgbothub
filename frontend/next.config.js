const createNextIntlPlugin = require('next-intl/plugin');

const withNextIntl = createNextIntlPlugin('./src/i18n/request.ts');

/** @type {import('next').NextConfig} */
const nextConfig = {
  allowedDevOrigins: ['127.0.0.1'],
  env: {
    NEXT_PUBLIC_APP_VERSION: require('./package.json').version,
  },
  productionBrowserSourceMaps: process.env.SOURCE_MAPS === 'true',
  // ⚠️ 不要开启 output: 'standalone'。
  // 生产由 systemd(telegrambothub-frontend) 以  运行，
  // 而  与 standalone 不兼容，会导致 server action 失效，
  // studio 等重度 server-action 页面会报 “Server Reference ID did not match”
  // 并被 Next.js 包成 “Reload” 浮层，整页打不开。
  async redirects() {
    return [
      // 静态资源（API 文档等）不参与 locale 路由：/CN/docs/* 回落到 /docs/*
      // 文档内部按 NEXT_LOCALE cookie 自动切换中英文
      { source: '/CN/docs/:path*', destination: '/docs/:path*', permanent: false },
    ];
  },
};

module.exports = withNextIntl(nextConfig);
