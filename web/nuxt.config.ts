// https://nuxt.com/docs/api/configuration/nuxt-config
export default defineNuxtConfig({
  compatibilityDate: '2025-01-01',

  ssr: false,

  modules: [
    '@nuxt/eslint',
    'vuetify-nuxt-module',
    '@pinia/nuxt',
    '@nuxtjs/google-fonts',
    '@nuxtjs/seo',
  ],

  googleFonts: {
    families: {
      Roboto: [100, 300, 400, 500, 700, 900],
      Manrope: [400, 500, 600, 700, 800],
      'Bricolage Grotesque': [600, 700, 800],
    },
    display: 'swap',
    download: true,
  },

  css: ['vuetify/styles', 'v-phone-input/styles', '~/assets/css/saubhagya.css'],

  site: {
    url: process.env.APP_URL || 'https://httpsms.com',
    name: process.env.APP_NAME || 'httpSMS',
    description:
      'Turn your Android phone into an SMS gateway. Send and receive text messages worldwide with a simple HTTP API — no SMS provider or short code required.',
    defaultLocale: 'en',
  },

  // Authenticated app routes that should never appear in search engines or the
  // sitemap. The marketing/blog/legal pages remain public and indexable.
  robots: {
    disallow: [
      '/messages',
      '/threads',
      '/settings',
      '/billing',
      '/bulk-messages',
      '/heartbeats',
      '/phone-api-keys',
      '/search-messages',
    ],
  },

  sitemap: {
    exclude: [
      '/messages',
      '/threads',
      '/threads/**',
      '/settings',
      '/billing',
      '/bulk-messages',
      '/heartbeats/**',
      '/phone-api-keys',
      '/search-messages',
      '/login',
    ],
  },

  // The app ships as a client-rendered SPA (ssr: false) served statically, so
  // runtime Satori OG-image generation is not available. Curated static OG
  // images are set per page instead.
  ogImage: {
    enabled: false,
  },

  // Static download assets in /public are valid at runtime but are not Nuxt
  // routes, so exclude them from link validation to avoid false positives.
  linkChecker: {
    excludeLinks: ['/templates/**'],
  },

  build: {
    transpile: ['vuetify', 'chart.js', 'vue-chartjs', 'v-phone-input'],
  },

  vite: {
    define: {
      'process.env.DEBUG': false,
    },
    optimizeDeps: {
      include: [
        '@mdi/js',
        'chartjs-adapter-moment',
        'date-fns',
        'firebase/app',
        'firebase/auth',
        'highlight.js/lib/core',
        'libphonenumber-js',
        'pusher-js',
        'qrcode',
      ],
    },
  },

  vuetify: {
    moduleOptions: {
      prefixComposables: true,
    },
    vuetifyOptions: {
      theme: {
        // Saubhagya Group family palette, shared with Griha Pravesh:
        // cream canvas, one maroon primary, Himalayan gold accent.
        defaultTheme: 'saubhagya',
        themes: {
          saubhagya: {
            dark: false,
            colors: {
              background: '#FAF6F1',
              surface: '#FFFFFF',
              'surface-variant': '#F3E3E7',
              'on-surface-variant': '#AB1F3D',
              'on-background': '#1F1A1C',
              'on-surface': '#1F1A1C',
              primary: '#AB1F3D',
              'primary-soft': '#F3E3E7',
              secondary: '#7A5410',
              gold: '#F6D9A0',
              'gold-soft': '#F5E7CC',
              muted: '#6E6467',
              success: '#0A7A4F',
              warning: '#B7791F',
              error: '#C62828',
              info: '#2F6B8F',
            },
          },
          // Night version of the same palette: warm charcoal instead of
          // cream, and a lighter rose so the maroon brand colour stays
          // readable on dark surfaces.
          'saubhagya-dark': {
            dark: true,
            colors: {
              background: '#141012',
              surface: '#1F191C',
              'surface-bright': '#2A2326',
              'surface-light': '#2A2326',
              'surface-variant': '#3A1F28',
              'on-surface-variant': '#F5B8C7',
              'on-background': '#F3ECEE',
              'on-surface': '#F3ECEE',
              primary: '#EF7A93',
              'on-primary': '#2B0A13',
              'primary-soft': '#3D1A24',
              secondary: '#E8BD6A',
              'on-secondary': '#2A1D05',
              gold: '#4A3816',
              'gold-soft': '#3A2E18',
              muted: '#A89D99',
              success: '#4CC38A',
              warning: '#E6A940',
              error: '#F07171',
              info: '#72AEDB',
            },
          },
        },
      },
      defaults: {
        VCard: { rounded: 'xl', elevation: 0, class: 'sg-card' },
        VBtn: { rounded: 'pill', class: 'text-none' },
        VAppBar: { flat: true, color: 'background' },
        VTextField: { variant: 'outlined', rounded: 'lg' },
        VTextarea: { variant: 'outlined', rounded: 'lg' },
        VSelect: { variant: 'outlined', rounded: 'lg' },
        VChip: { rounded: 'pill' },
      },
      icons: {
        defaultSet: 'mdi-svg',
      },
    },
  },

  runtimeConfig: {
    public: {
      apiBaseUrl: process.env.API_BASE_URL || 'http://localhost:8000',
      clientVersion: process.env.GITHUB_RUN_ID || 'dev',
      appUrl: process.env.APP_URL || 'https://httpsms.com',
      appName: process.env.APP_NAME || 'HTTP SMS',
      appGithubUrl:
        process.env.APP_GITHUB_URL || 'https://github.com/NdoleStudio/httpsms',
      appDocumentationUrl:
        process.env.APP_DOCUMENTATION_URL || 'https://docs.httpsms.com',
      appDownloadUrl:
        process.env.APP_DOWNLOAD_URL || 'https://apk.httpsms.com/HttpSms.apk',
      appEnv: process.env.APP_ENV || 'production',
      cloudflareTurnstileSiteKey:
        process.env.CLOUDFLARE_TURNSTILE_SITE_KEY || '',
      pusherKey: process.env.PUSHER_KEY || '',
      pusherCluster: process.env.PUSHER_CLUSTER || '',
      firebaseApiKey: process.env.FIREBASE_API_KEY || '',
      firebaseAuthDomain: process.env.FIREBASE_AUTH_DOMAIN || '',
      firebaseProjectId: process.env.FIREBASE_PROJECT_ID || '',
      firebaseMessagingSenderId: process.env.FIREBASE_MESSAGING_SENDER_ID || '',
      firebaseAppId: process.env.FIREBASE_APP_ID || '',
      firebaseMeasurementId: process.env.FIREBASE_MEASUREMENT_ID || '',
    },
  },

  nitro: {
    prerender: {
      routes: [],
      failOnError: false,
    },
  },

  routeRules: {
    '/messages': { robots: false },
    '/threads': { robots: false },
    '/threads/**': { robots: false },
    '/settings': { robots: false },
    '/billing': { robots: false },
    '/bulk-messages': { robots: false },
    '/heartbeats/**': { robots: false },
    '/phone-api-keys': { robots: false },
    '/search-messages': { robots: false },
  },

  app: {
    head: {
      titleTemplate: '%s',
      title: 'Convert your android phone into an SMS gateway - httpSMS',
      htmlAttrs: { lang: 'en' },
      script: [
        { src: '/integrations.js', async: true, defer: true },
        {
          src: 'https://lmsqueezy.com/affiliate.js',
          async: true,
          defer: true,
        },
        {
          src: 'https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit',
        },
      ],
      meta: [
        { charset: 'utf-8' },
        { name: 'viewport', content: 'width=device-width, initial-scale=1' },
        {
          name: 'description',
          content:
            'Use your android phone to send and receive SMS messages using a simple HTTP API.',
        },
        { name: 'format-detection', content: 'telephone=no' },
        { name: 'twitter:site', content: '@NdoleStudio' },
        { name: 'twitter:card', content: 'summary_large_image' },
        {
          property: 'og:title',
          content: 'Convert your android phone into an SMS gateway - httpSMS',
        },
        {
          property: 'og:description',
          content:
            'Use your android phone to send and receive SMS messages using a simple HTTP API.',
        },
        {
          property: 'og:image',
          content: 'https://httpsms.com/header.png',
        },
      ],
      link: [
        { rel: 'icon', type: 'image/x-icon', href: '/favicon.ico' },
        {
          rel: 'icon',
          type: 'image/png',
          sizes: '192x192',
          href: '/icon-192.png',
        },
        {
          rel: 'apple-touch-icon',
          sizes: '180x180',
          href: '/apple-touch-icon.png',
        },
      ],
    },
  },
})
