<script setup>
defineProps({ name: String })
const icons = {
  calendar: 'M4 5h16v16H4z M8 3v4m8-4v4M4 10h16M8 14h2m4 0h2M8 17h2',
  user: 'M16 8a4 4 0 1 1-8 0 4 4 0 1 1 8 0 M4 21a8 7 0 0 1 16 0',
  users: 'M14 8a4 4 0 1 1-8 0 4 4 0 1 1 8 0 M3 21a7 7 0 0 1 14 0 M18 5a4 4 0 0 1 0 7m1 4q3 1 3 5',
  exit: 'M11 4H4v16h7 M9 12h12m-5-5 5 5-5 5',
  plus: 'M12 5v14M5 12h14', check: 'm4 12 5 5 11-11',
  arrow: 'M4 12h16m-6-6 6 6-6 6', next: 'm9 6 6 6-6 6', back:'m15 6-6 6 6 6',
  close:'m6 6 12 12M6 18 18 6', clock:'M21 12a9 9 0 1 1-18 0 9 9 0 1 1 18 0M12 7v5l3 2',
  phone:'M5 3h4l2 5-3 2q2 4 6 6l2-3 5 2v4q0 3-5 2Q5 17 3 7 2 3 5 3z',
  weights:'m6 4-2 2 14 14 2-2z M3 9l6-6m6 18 6-6M5 11l6-6m2 14 6-6',
  yoga:'M12 6a2 2 0 1 0 0-4 2 2 0 1 0 0 4zm0 3v7m-9-3 5-1 4-3 4 3 5 1M9 15l-6 4q8 4 14 1l4-1-6-4m-5 3 5 2',
  bolt:'M14 2 4 14h7l-1 8 10-12h-7z',
  heart:'M12 21 4 13C-3 5 8 0 12 7c4-7 15-2 8 6z',
  history:'M3 11a9 9 0 1 1 2 7M3 5v6h6m3-4v5l3 2',
  search:'M18 10a7 7 0 1 1-14 0 7 7 0 1 1 14 0zm-2 6 5 5',
  card:'M3 5h18v14H3zM3 10h18M7 15h3',
  eye:'M2 12Q12 -3 22 12Q12 27 2 12ZM15 12a3 3 0 1 1-6 0 3 3 0 1 1 6 0'
}
</script>

<template>
  <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor"
       stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
    <path :d="icons[name]" />
  </svg>
</template>
