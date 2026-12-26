import { mount } from 'svelte'
import { reportUncaughtErrors } from '$features/logs'
import './app.css'
import App from './App.svelte'

reportUncaughtErrors()
mount(App, { target: document.getElementById('app')! })
