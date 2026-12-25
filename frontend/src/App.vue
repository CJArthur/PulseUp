<script setup>
import { computed, onMounted } from 'vue'
import { page, tab, navigate, send, notice, credentials, initials } from './club'
import Login from './Login.vue'
import Schedule from './Schedule.vue'
import Sales from './Sales.vue'
import Profile from './Profile.vue'
import Icon from './Icon.vue'

const menu = {
  client: [['', 'Расписание', 'calendar'], ['mine','Мои занятия','bolt'], ['trainers','Тренеры','users'], ['history','История','history'],['profile','Профиль','user']],
  admin: [['','Расписание','calendar'], ['attendance','Посещения','check']],
  manager: [['','Клиенты','users'], ['requests','Заявки','clock'], ['payments','Продажи','card']]
}
const role = { client: 'Клиент', admin: 'Администратор', manager: 'Менеджер по продажам' }
const me = computed(() => page.value?.Me)
onMounted(() => navigate(''))
</script>

<template>
  <div v-if="notice" role="status" class="toast" @click="notice = ''">{{ notice }}</div>
  <div v-if="!page" class="loading"><button @click="navigate('')">Загрузить PulseUp</button></div>
  <Login v-else-if="!me.ID || me.Temporary" :key="me.ID"/>
  <template v-else>
    <header>
      <div class="wrap top">
        <a href="/" class="brand" @click.prevent="navigate('')"><i></i>PulseUp</a>
        <nav>
          <button v-for="[key,title,icon] in menu[me.Role]" :key="key" :class="{active:tab===key}" @click="navigate(key)">
            <Icon :name="icon"/>{{ title }}<span v-if="key==='requests' && page.Requests">{{ page.Requests }}</span>
          </button>
        </nav>
        <div class="identity">
          <button class="identity" :disabled="me.Role!=='client'" @click="navigate('profile')">
            <span class="avatar">{{ initials(me.Name) }}</span>
            <span class="who">{{ me.Name }}<small>{{ role[me.Role] }}</small></span>
          </button>
          <button class="icon" title="Выйти" aria-label="Выйти" @click="send('logout')"><Icon name="exit"/></button>
        </div>
      </div>
    </header>
    <main class="wrap">
      <Profile v-if="tab==='profile' && me.Role==='client'"/>
      <Sales v-else-if="me.Role==='manager'"/>
      <Schedule v-else :key="tab"/>
    </main>
    <div v-if="credentials" class="overlay">
      <section class="panel compact" role="dialog" aria-label="Доступ клиента">
        <h2>Клиент создан</h2>
        <p>Передай клиенту логин и временный пароль. Они показываются один раз.</p>
        <strong class="credentials">{{ credentials }}</strong>
        <button class="dark" @click="credentials=''">Готово</button>
      </section>
    </div>
  </template>
</template>
