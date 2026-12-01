// Refuse to start in production without an explicit API base. The
// nuxt.config default points at localhost, which would silently send every
// production request to the visitor's own machine. Checking at server start
// (not at build time) keeps CI and image builds working without the variable.
export default defineNitroPlugin(() => {
  if (process.env.NODE_ENV === 'production' && !process.env.NUXT_PUBLIC_API_BASE) {
    throw new Error(
      'NUXT_PUBLIC_API_BASE must be set in production; refusing to start with the localhost default.'
    )
  }
})
