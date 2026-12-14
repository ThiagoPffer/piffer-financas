import '@fontsource/ibm-plex-sans/300.css'
import '@fontsource/ibm-plex-sans/400.css'
import '@fontsource/ibm-plex-sans/500.css'
import '@fontsource/ibm-plex-sans/600.css'
import './estilo.css'
import { aplicarTema } from './lib/tema'
import { mount } from 'svelte'
import App from './App.svelte'

aplicarTema()

const app = mount(App, { target: document.getElementById('app')! })

export default app
