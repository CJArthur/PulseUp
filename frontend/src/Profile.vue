<script setup>
import { ref } from 'vue'
import { page, send, busy, date, notify } from './club'

const edit = ref('')
async function save(event) {
  const values = new FormData(event.target)
  if (edit.value === 'password' && values.get('password') !== values.get('repeat')) {
    notify('Пароли не совпадают')
    return
  }
  const path = edit.value === 'password' ? 'password' : 'client/' + edit.value
  if (await send(path, values)) edit.value = ''
}
function formFields(event) { return new FormData(event.target) }
</script>

<template>
  <h1>Мой профиль</h1>
  <div class="columns">
    <form class="panel" @submit.prevent="send('client/profile', formFields($event))">
      <h2>Личные данные</h2>
      <label>ФИО<input name="name" autocomplete="name" :value="page.Me.Name" minlength="2" maxlength="80" required></label>
      <label>Телефон<input type="tel" autocomplete="tel" name="phone" :value="page.Profile.Phone" placeholder="+7 900 000-00-00"></label>
      <div class="pair">
        <label>Рост, см<input type="number" min="50" max="260" name="height" :value="page.Profile.Height" placeholder="175"></label>
        <label>Вес, кг<input type="number" min="15" max="500" step="0.1" name="weight" :value="page.Profile.Weight" placeholder="70"></label>
      </div>
      <small>Телефон, рост и вес указывать необязательно. Эти данные видны только тебе.</small>
      <button class="dark" :disabled="busy">Сохранить данные</button>
    </form>
    <div>
      <section class="panel">
        <h2>Абонемент</h2>
        <p>{{ page.Active ? 'Действует до ' + date(page.Me.Until) : 'Сейчас нет действующего абонемента' }}</p>
        <p v-if="page.Pending" class="pill">Заявка у менеджера</p>
        <button v-else class="primary" @click="send('client/renew')">Отправить заявку на продление</button>
        <small>30 дней · 3 500 ₽ · оплата в клубе</small>
      </section>
      <section class="panel">
        <h2>Вход в аккаунт</h2>
        <p>Логин: <b>{{ page.Me.Login }}</b></p>
        <div class="flex">
          <button class="line" @click="edit='login'">Сменить логин</button>
          <button class="line" @click="edit='password'">Сменить пароль</button>
        </div>
        <form v-if="edit" @submit.prevent="save" :key="edit">
          <label>Текущий пароль<input name="current" type="password" required autocomplete="current-password"></label>
          <label v-if="edit==='login'">Новый логин
            <input name="login" required minlength="3" maxlength="32" autocomplete="username">
            <small>Латинские буквы и цифры, внутри можно использовать . _ и -</small>
          </label>
          <template v-else>
            <label>Новый пароль<input name="password" type="password" minlength="8" required autocomplete="new-password"></label>
            <label>Повтори пароль<input name="repeat" type="password" required autocomplete="new-password"></label>
            <small>После смены пароля потребуется войти заново.</small>
          </template>
          <button class="dark" :disabled="busy">Сохранить</button>
          <button type="button" @click="edit=''">Отмена</button>
        </form>
      </section>
    </div>
  </div>
</template>
