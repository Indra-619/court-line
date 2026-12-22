<template>
  <div id="app">
    <Navbar />
    <main>
      <NuxtPage />
    </main>
  </div>
</template>

<script setup>
const { initAuth } = useAuth()

onMounted(() => {
  initAuth()
})
</script>

<style>
</style>
