import { createApp } from 'vue';
import 'bootswatch/dist/lux/bootstrap.min.css';
import './styles/index.css';
import './styles/design-system.css';
import './styles/student-pages.css';
import './styles/tutor-pages.css';
import './styles/theme.css';
import './styles/App.css';
import App from './App.vue';
import router from './router';
import { useTheme } from './composables/useTheme';

useTheme();
createApp(App).use(router).mount('#app');
