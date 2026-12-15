<script setup lang="ts">
import { listedAdopters } from '@theme/adopters'

// Every listed adopter that has a logo. Logos are all-white (#fff) on a transparent background.
const logoAdopters = listedAdopters.filter(adopter => adopter.logo)
</script>

<template>
<div v-if="logoAdopters.length" class="mt-24 md:mt-32 px-6 md:px-12 text-center content-container">
  <h2 class="font-heading!">Used by teams at</h2>

  <!-- Dark band, so the white logos stay visible whatever the page theme is -->
  <div class="adopter-logos mt-10 md:mt-14 bg-black rounded-xl border border-[#363636] px-6 py-10 md:px-12 md:py-14">
    <ul class="flex flex-wrap justify-center items-center gap-x-10 gap-y-8 md:gap-x-14 md:gap-y-10 list-none m-0! p-0!">
      <li v-for="adopter in logoAdopters" :key="adopter.name" class="m-0! p-0! flex items-center">
        <img
          :src="adopter.logo"
          :alt="adopter.name"
          :width="adopter.logoWidth"
          :height="adopter.logoHeight"
          :style="{ '--logo-h': adopter.logoHeight }"
          class="adopter-logo w-auto max-w-[70vw]"
          loading="lazy">
      </li>
    </ul>
  </div>

  <div class="mt-10">
    <a href="/adopters/" class="kit-button inline-flex! items-center gap-2.5">
      See all adopters
      <svg xmlns="http://www.w3.org/2000/svg" width="21" height="17" viewBox="0 0 21 17" fill="none" aria-hidden="true">
        <path d="M15.7625 2.20004H16.5125V11.2H15.0125V4.75942L5.79375 13.9782L5.2625 14.5094L4.20312 13.45L4.73438 12.9188L13.9531 3.70004H7.5125V2.20004H15.7625Z" fill="currentColor"/>
      </svg>
    </a>
  </div>
</div>
</template>

<style scoped>
/* Logos are sized per entry so they look the same height, and shrink a little on small screens. */
.adopter-logo {
  height: calc(var(--logo-h) * 0.8px);
}

@media (min-width: 768px) {
  .adopter-logo {
    height: calc(var(--logo-h) * 1px);
  }
}
</style>
