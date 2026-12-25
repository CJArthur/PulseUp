<script setup>
import { page, busy } from './club'
const emit = defineEmits(['create','close'])
function create(event) { emit('create', new FormData(event.target)) }
</script>

<template>
  <div class="overlay" @click.self="$emit('close')" @keydown.esc="$emit('close')">
    <form class="panel compact" @submit.prevent="create">
      <h2>Новое занятие</h2>
      <label>Название<input name="title" placeholder="Йога" maxlength="60" required></label>
      <label>Тренер<select name="trainer" required>
        <option v-for="t in page.Trainers" :key="t.ID" :value="t.ID">{{ t.Name }}</option>
      </select></label>
      <label>Начало (МСК)<input type="datetime-local" name="starts" :min="page.Current" required></label>
      <div class="pair">
        <label>Мест<input name="capacity" type="number" min="1" max="100" value="12" required></label>
        <label>Длительность, мин<input name="duration" type="number" min="1" max="480" value="60" required></label>
      </div>
      <button class="primary" :disabled="busy">Добавить в расписание</button>
      <button type="button" @click="$emit('close')">Отмена</button>
    </form>
  </div>
</template>
