export const developerTermsVersion = '2026-12-18'

export const developerTermsDate = new Date(`${developerTermsVersion}T00:00:00Z`).toLocaleDateString('en-GB', {
  day: 'numeric',
  month: 'long',
  year: 'numeric',
  timeZone: 'UTC',
})
