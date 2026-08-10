import type { MetadataRoute } from 'next';

const SITE_URL = 'https://www.telegrambothub.com';

export default function robots(): MetadataRoute.Robots {
  return {
    rules: {
      userAgent: '*',
      allow: '/',
      disallow: [
        '/admin/',
        '/settings/',
        '/profile/',
        '/analytics/',
        '/upgrade/',
        '/api/',
      ],
    },
    sitemap: `${SITE_URL}/sitemap.xml`,
    host: SITE_URL,
  };
}
