import { createApp } from 'vue'
import App from './App.vue'
import ProjectWindow from './ProjectWindow.vue'
import './style.css'
import './catalog.css'
import './recipe.css'

const project = new URLSearchParams(window.location.search).get('view') === 'project'
createApp(project ? ProjectWindow : App).mount('#app')
