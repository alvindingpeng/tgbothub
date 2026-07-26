/** @type {import('tailwindcss').Config} */
module.exports = {
  content: [
    './src/pages/**/*.{js,ts,jsx,tsx,mdx}',
    './src/components/**/*.{js,ts,jsx,tsx,mdx}',
    './src/app/**/*.{js,ts,jsx,tsx,mdx}',
  ],
  theme: {
    extend: {
      colors: {
        primary: '#F8FAFC',
        card: '#FFFFFF',
        tertiary: '#F1F5F9',
        hover: '#E2E8F0',
        border: '#E2E8F0',
        'border-light': '#CBD5E1',
        'text-primary': '#0F172A',
        'text-secondary': '#64748B',
        'text-muted': '#94A3B8',
        accent: '#3B82F6',
        'accent-hover': '#2563EB',
        success: '#10B981',
        warning: '#F59E0B',
        danger: '#EF4444',
        telegram: '#229ED9',
        violet: '#8B5CF6',
      },
      borderRadius: {
        card: '12px',
      },
    },
    boxShadow: {
      sm: '0 1px 2px 0 rgba(15 23 42 / 0.04)',
      md: '0 4px 12px -2px rgba(15 23 42 / 0.06) 0 2px 6px -2px rgba(15 23 42 / 0.04)',
      lg: '0 12px 28px -6px rgba(15 23 42 / 0.08) 0 4px 10px -4px rgba(15 23 42 / 0.05)',
      DEFAULT: '0 1px 3px 0 rgba(15 23 42 / 0.1) 0 1px 2px -1px rgba(15 23 42 / 0.1)',
      none: 'none',
    },
  },
  plugins: [],
};
