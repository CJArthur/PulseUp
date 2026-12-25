<script setup>
import { ref } from 'vue'
import { page, send, busy, notify } from './club'
import Icon from './Icon.vue'

const demo = import.meta.env.VITE_DEMO !== 'false'
const login = ref('')
const password = ref('')
const repeat = ref('')
const show = ref(false)

function fill(role) {
  login.value = role
  password.value = 'pulse123'
}
function enter() {
  if (page.value.Me.Temporary) {
    if (password.value !== repeat.value) return notify('Пароли не совпадают')
    return send('password', { password:password.value })
  }
  return send('login', { login:login.value, password:password.value })
}
</script>

<template>
  <main class="login">
    <section class="poster">
      <div class="brand"><i></i>PulseUp</div>
      <h1>Тренируйся<br>в своём <em>ритме.</em></h1>
    </section>
    <section class="entry">
      <form @submit.prevent="enter">
        <div class="brand"><i></i>PulseUp</div>
        <template v-if="page.Me.Temporary">
          <h1>Смена пароля</h1>
          <p>Придумай свой пароль для входа в клуб.</p>
        </template>
        <template v-else>
          <h1>Вход в клуб</h1>
          <p>Введи логин и пароль от своего кабинета</p>
          <label>Логин<input v-model.trim="login" required autocomplete="username" placeholder="Твой логин"></label>
        </template>
        <label>{{ page.Me.Temporary ? 'Новый пароль' : 'Пароль' }}
          <span class="password">
            <input v-model="password" :type="show?'text':'password'" :minlength="page.Me.Temporary?8:1" required
              :autocomplete="page.Me.Temporary?'new-password':'current-password'" placeholder="Введи пароль">
            <button type="button" class="icon" :aria-label="show?'Скрыть пароль':'Показать пароль'" :aria-pressed="show" @click="show=!show"><Icon name="eye"/></button>
          </span>
        </label>
        <label v-if="page.Me.Temporary">Повтори пароль<input type="password" v-model="repeat" autocomplete="new-password" required></label>
        <button class="primary wide" :disabled="busy">{{ page.Me.Temporary ? 'Сохранить и войти заново' : 'Войти' }}<Icon name="arrow"/></button>
        <button v-if="page.Me.Temporary" type="button" class="link" @click="send('logout')">Выйти</button>
        <div class="demo" v-else-if="demo">
          <small>Демо-доступ</small>
          <div class="flex">
            <button v-for="(title,key) in {client:'Клиент',manager:'Менеджер',admin:'Админ'}"
              type="button" :key="key" class="line" @click="fill(key)">{{ title }}</button>
          </div>
        </div>
      </form>
    </section>
  </main>
</template>
