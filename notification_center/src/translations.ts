export type Language =
  'en' | 'fr' | 'es' | 'de' | 'zh' | 'hi' | 'ar' | 'pt' | 'ru' | 'ja' | 'pl' | 'cs' | 'sk'

export interface TranslationObject {
  [key: string]: {
    [key in Language]?: string
  }
}

export const translations: TranslationObject = {
  emailTracking: {
    en: 'Email tracking',
    fr: 'Suivi des e-mails',
    es: 'Seguimiento del correo',
    de: 'E-Mail-Tracking',
    zh: '邮件跟踪',
    hi: 'ईमेल ट्रैकिंग',
    ar: 'تتبع البريد الإلكتروني',
    pt: 'Rastreamento de e-mail',
    ru: 'Отслеживание писем',
    ja: 'メールの計測',
    pl: 'Śledzenie wiadomości',
    cs: 'Sledování e-mailů',
    sk: 'Sledovanie e-mailov'
  },
  opens: {
    en: 'Opens',
    fr: 'Ouvertures',
    es: 'Aperturas',
    de: 'Öffnungen',
    zh: '打开',
    hi: 'खोलना',
    ar: 'الفتح',
    pt: 'Aberturas',
    ru: 'Открытия',
    ja: '開封',
    pl: 'Otwarcia',
    cs: 'Otevření',
    sk: 'Otvorenia'
  },
  clicks: {
    en: 'Clicks',
    fr: 'Clics',
    es: 'Clics',
    de: 'Klicks',
    zh: '点击',
    hi: 'क्लिक',
    ar: 'النقرات',
    pt: 'Cliques',
    ru: 'Клики',
    ja: 'クリック',
    pl: 'Kliknięcia',
    cs: 'Kliknutí',
    sk: 'Kliknutia'
  },
  off: {
    en: 'Off',
    fr: 'Désactivé',
    es: 'Desactivado',
    de: 'Aus',
    zh: '已关闭',
    hi: 'बंद',
    ar: 'متوقف',
    pt: 'Desativado',
    ru: 'Выкл.',
    ja: 'オフ',
    pl: 'Wyłączone',
    cs: 'Vypnuto',
    sk: 'Vypnuté'
  },
  saveChoices: {
    en: 'Save choices',
    fr: 'Enregistrer mes choix',
    es: 'Guardar preferencias',
    de: 'Auswahl speichern',
    zh: '保存选择',
    hi: 'विकल्प सहेजें',
    ar: 'حفظ الخيارات',
    pt: 'Salvar escolhas',
    ru: 'Сохранить',
    ja: '設定を保存',
    pl: 'Zapisz wybór',
    cs: 'Uložit volby',
    sk: 'Uložiť voľby'
  },
  stopTracking: {
    en: 'Turn off tracking',
    fr: 'Désactiver le suivi',
    es: 'Desactivar seguimiento',
    de: 'Tracking deaktivieren',
    zh: '关闭跟踪',
    hi: 'ट्रैकिंग बंद करें',
    ar: 'إيقاف التتبع',
    pt: 'Desativar rastreamento',
    ru: 'Отключить отслеживание',
    ja: '計測を停止',
    pl: 'Wyłącz śledzenie',
    cs: 'Vypnout sledování',
    sk: 'Vypnúť sledovanie'
  },
  savedChoices: {
    en: 'Saved',
    fr: 'Enregistré',
    es: 'Guardado',
    de: 'Gespeichert',
    zh: '已保存',
    hi: 'सहेजा गया',
    ar: 'تم الحفظ',
    pt: 'Salvo',
    ru: 'Сохранено',
    ja: '保存しました',
    pl: 'Zapisano',
    cs: 'Uloženo',
    sk: 'Uložené'
  },

  cancel: {
    en: 'Cancel',
    fr: 'Annuler',
    es: 'Cancelar',
    de: 'Abbrechen',
    zh: '取消',
    hi: 'रद्द करें',
    ar: 'إلغاء',
    pt: 'Cancelar',
    ru: 'Отмена',
    ja: 'キャンセル',
    pl: 'Anuluj',
    cs: 'Zrušit',
    sk: 'Zrušiť'
  },
  loading: {
    en: 'Loading...',
    fr: 'Chargement...',
    es: 'Cargando...',
    de: 'Wird geladen...',
    zh: '加载中...',
    hi: 'लोड हो रहा है...',
    ar: 'جاري التحميل...',
    pt: 'Carregando...',
    ru: 'Загрузка...',
    ja: '読み込み中...',
    cs: 'Načítání…',
    sk: 'Načítava sa…',
    pl: 'Ładowanie...'
  },
  error: {
    en: 'Error',
    fr: 'Erreur',
    es: 'Error',
    de: 'Fehler',
    zh: '错误',
    hi: 'त्रुटि',
    ar: 'خطأ',
    pt: 'Erro',
    ru: 'Ошибка',
    ja: 'エラー',
    cs: 'Chyba',
    sk: 'Chyba',
    pl: 'Błąd'
  },
  missingParameters: {
    en: 'Missing required parameters. Please check the URL.',
    fr: "Paramètres requis manquants. Veuillez vérifier l'URL.",
    es: 'Faltan parámetros requeridos. Por favor, compruebe la URL.',
    de: 'Erforderliche Parameter fehlen. Bitte überprüfen Sie die URL.',
    zh: '缺少必需的参数。请检查URL。',
    hi: 'आवश्यक पैरामीटर गायब हैं। कृपया URL जांचें।',
    ar: 'معلمات مطلوبة مفقودة. يرجى التحقق من عنوان URL.',
    pt: 'Parâmetros necessários ausentes. Por favor, verifique o URL.',
    ru: 'Отсутствуют необходимые параметры. Пожалуйста, проверьте URL.',
    ja: '必要なパラメータが不足しています。URLを確認してください。',
    cs: 'Chybí povinné údaje. Zkontrolujte odkaz.',
    sk: 'Chýbajú povinné údaje. Skontrolujte odkaz.',
    pl: 'Brakuje wymaganych parametrów. Sprawdź adres URL.'
  },
  emailSubscriptions: {
    en: 'Email Subscriptions',
    fr: 'Abonnements par e-mail',
    es: 'Suscripciones de correo electrónico',
    de: 'E-Mail-Abonnements',
    zh: '电子邮件订阅',
    hi: 'ईमेल सदस्यता',
    ar: 'اشتراكات البريد الإلكتروني',
    pt: 'Assinaturas de e-mail',
    ru: 'Подписки на электронную почту',
    ja: 'メール配信登録',
    cs: 'Odběry e-mailů',
    sk: 'Odbery e-mailov',
    pl: 'Subskrypcje e-mail'
  },
  welcome: {
    en: 'Welcome,',
    fr: 'Bienvenue,',
    es: 'Bienvenido,',
    de: 'Willkommen,',
    zh: '欢迎，',
    hi: 'स्वागत है,',
    ar: 'مرحبًا،',
    pt: 'Bem-vindo,',
    ru: 'Добро пожаловать,',
    ja: 'ようこそ、',
    cs: 'Vítejte,',
    sk: 'Vitajte,',
    pl: 'Witaj,'
  },
  processing: {
    en: 'Processing...',
    fr: 'Traitement...',
    es: 'Procesando...',
    de: 'Verarbeitung...',
    zh: '处理中...',
    hi: 'प्रोसेसिंग...',
    ar: 'جاري المعالجة...',
    pt: 'Processando...',
    ru: 'Обработка...',
    ja: '処理中...',
    cs: 'Zpracování…',
    sk: 'Spracúva sa…',
    pl: 'Przetwarzanie...'
  },
  subscribe: {
    en: 'Subscribe',
    fr: "S'abonner",
    es: 'Suscribirse',
    de: 'Abonnieren',
    zh: '订阅',
    hi: 'सदस्यता लें',
    ar: 'اشترك',
    pt: 'Assinar',
    ru: 'Подписаться',
    ja: '登録する',
    cs: 'Přihlásit se',
    sk: 'Prihlásiť sa',
    pl: 'Subskrybuj'
  },
  resubscribe: {
    en: 'Resubscribe',
    fr: 'Se réabonner',
    es: 'Volver a suscribirse',
    de: 'Erneut abonnieren',
    zh: '重新订阅',
    hi: 'फिर से सदस्यता लें',
    ar: 'إعادة الاشتراك',
    pt: 'Assinar novamente',
    ru: 'Подписаться снова',
    ja: '再登録する',
    cs: 'Znovu se přihlásit',
    sk: 'Znova sa prihlásiť',
    pl: 'Subskrybuj ponownie'
  },
  unsubscribe: {
    en: 'Unsubscribe',
    fr: 'Se désabonner',
    es: 'Darse de baja',
    de: 'Abbestellen',
    zh: '取消订阅',
    hi: 'सदस्यता समाप्त करें',
    ar: 'إلغاء الاشتراك',
    pt: 'Cancelar assinatura',
    ru: 'Отписаться',
    ja: '登録解除',
    cs: 'Odhlásit se',
    sk: 'Odhlásiť sa',
    pl: 'Anuluj subskrypcję'
  },
  noSubscriptions: {
    en: 'No subscriptions settings available.',
    fr: "Aucun paramètre d'abonnement disponible.",
    es: 'No hay configuraciones de suscripción disponibles.',
    de: 'Keine Abonnement-Einstellungen verfügbar.',
    zh: '没有可用的订阅设置。',
    hi: 'कोई सदस्यता सेटिंग उपलब्ध नहीं है।',
    ar: 'لا توجد إعدادات اشتراكات متاحة.',
    pt: 'Nenhuma configuração de assinatura disponível.',
    ru: 'Настройки подписок недоступны.',
    ja: '利用可能な購読設定はありません。',
    cs: 'Nastavení odběrů není k dispozici.',
    sk: 'Nastavenia odberov nie sú k dispozícii.',
    pl: 'Brak dostępnych ustawień subskrypcji.'
  },
  visitWebsite: {
    en: 'Visit our website',
    fr: 'Visitez notre site web',
    es: 'Visite nuestro sitio web',
    de: 'Besuchen Sie unsere Website',
    zh: '访问我们的网站',
    hi: 'हमारी वेबसाइट पर जाएँ',
    ar: 'زيارة موقعنا',
    pt: 'Visite nosso site',
    ru: 'Посетите наш сайт',
    ja: 'ウェブサイトにアクセス',
    cs: 'Navštivte náš web',
    sk: 'Navštívte náš web',
    pl: 'Odwiedź naszą stronę'
  },
  successSubscribed: {
    en: 'Successfully subscribed',
    fr: 'Abonnement réussi',
    es: 'Suscripción exitosa',
    de: 'Erfolgreich abonniert',
    zh: '订阅成功',
    hi: 'सफलतापूर्वक सदस्यता ली गई',
    ar: 'تم الاشتراك بنجاح',
    pt: 'Assinatura bem-sucedida',
    ru: 'Успешная подписка',
    ja: '登録が完了しました',
    cs: 'Odběr byl aktivován.',
    sk: 'Odber bol aktivovaný.',
    pl: 'Pomyślnie zasubskrybowano'
  },
  successUnsubscribed: {
    en: 'Successfully unsubscribed',
    fr: 'Désabonnement réussi',
    es: 'Cancelación exitosa',
    de: 'Erfolgreich abbestellt',
    zh: '已成功取消订阅',
    hi: 'सफलतापूर्वक सदस्यता समाप्त की गई',
    ar: 'تم إلغاء الاشتراك بنجاح',
    pt: 'Cancelamento bem-sucedido',
    ru: 'Успешная отписка',
    ja: '登録解除が完了しました',
    cs: 'Odběr byl zrušen.',
    sk: 'Odber bol zrušený.',
    pl: 'Pomyślnie anulowano subskrypcję'
  },
  failedSubscribe: {
    en: 'Failed to subscribe. Please try again.',
    fr: "Échec de l'abonnement. Veuillez réessayer.",
    es: 'Error al suscribirse. Por favor, inténtelo de nuevo.',
    de: 'Abonnement fehlgeschlagen. Bitte versuchen Sie es erneut.',
    zh: '订阅失败。请重试。',
    hi: 'सदस्यता लेने में विफल। कृपया पुन: प्रयास करें।',
    ar: 'فشل الاشتراك. يرجى المحاولة مرة أخرى.',
    pt: 'Falha na assinatura. Por favor, tente novamente.',
    ru: 'Не удалось подписаться. Пожалуйста, попробуйте снова.',
    ja: '登録に失敗しました。もう一度お試しください。',
    cs: 'Přihlášení se nezdařilo. Zkuste to znovu.',
    sk: 'Prihlásenie zlyhalo. Skúste to znova.',
    pl: 'Nie udało się zasubskrybować. Spróbuj ponownie.'
  },
  failedUnsubscribe: {
    en: 'Failed to unsubscribe. Please try again.',
    fr: 'Échec du désabonnement. Veuillez réessayer.',
    es: 'Error al darse de baja. Por favor, inténtelo de nuevo.',
    de: 'Abbestellung fehlgeschlagen. Bitte versuchen Sie es erneut.',
    zh: '取消订阅失败。请重试。',
    hi: 'सदस्यता समाप्त करने में विफल। कृपया पुन: प्रयास करें।',
    ar: 'فشل إلغاء الاشتراك. يرجى المحاولة مرة أخرى.',
    pt: 'Falha no cancelamento. Por favor, tente novamente.',
    ru: 'Не удалось отписаться. Пожалуйста, попробуйте снова.',
    ja: '登録解除に失敗しました。もう一度お試しください。',
    cs: 'Odhlášení se nezdařilo. Zkuste to znovu.',
    sk: 'Odhlásenie zlyhalo. Skúste to znova.',
    pl: 'Nie udało się anulować subskrypcji. Spróbuj ponownie.'
  },
  failedToLoad: {
    en: 'Failed to load notifications',
    fr: 'Échec du chargement des notifications',
    es: 'Error al cargar las notificaciones',
    de: 'Benachrichtigungen konnten nicht geladen werden',
    zh: '无法加载通知',
    hi: 'सूचनाओं को लोड करने में विफल',
    ar: 'فشل في تحميل الإشعارات',
    pt: 'Falha ao carregar notificações',
    ru: 'Не удалось загрузить уведомления',
    ja: '通知の読み込みに失敗しました',
    cs: 'Oznámení se nepodařilo načíst.',
    sk: 'Upozornenia sa nepodarilo načítať.',
    pl: 'Nie udało się załadować powiadomień'
  },
  successHeader: {
    en: '✓ Success!',
    fr: '✓ Succès !',
    es: '✓ ¡Éxito!',
    de: '✓ Erfolg!',
    zh: '✓ 成功！',
    hi: '✓ सफल!',
    ar: '✓ نجاح!',
    pt: '✓ Sucesso!',
    ru: '✓ Успех!',
    ja: '✓ 成功！',
    cs: 'Hotovo',
    sk: 'Hotovo',
    pl: '✓ Sukces!'
  },
  errorHeader: {
    en: '✗ Error',
    fr: '✗ Erreur',
    es: '✗ Error',
    de: '✗ Fehler',
    zh: '✗ 错误',
    hi: '✗ त्रुटि',
    ar: '✗ خطأ',
    pt: '✗ Erro',
    ru: '✗ Ошибка',
    ja: '✗ エラー',
    cs: 'Chyba',
    sk: 'Chyba',
    pl: '✗ Błąd'
  },
  confirmSubscriptionSuccess: {
    en: 'Subscription confirmed successfully!',
    fr: 'Abonnement confirmé avec succès !',
    es: '¡Suscripción confirmada con éxito!',
    de: 'Abonnement erfolgreich bestätigt!',
    zh: '订阅确认成功！',
    hi: 'सदस्यता सफलतापूर्वक पुष्टि की गई!',
    ar: 'تم تأكيد الاشتراك بنجاح!',
    pt: 'Assinatura confirmada com sucesso!',
    ru: 'Подписка успешно подтверждена!',
    ja: '登録が正常に確認されました！',
    cs: 'Odběr byl potvrzen.',
    sk: 'Odber bol potvrdený.',
    pl: 'Subskrypcja potwierdzona pomyślnie!'
  },
  confirmSubscriptionFailed: {
    en: 'Failed to confirm subscription',
    fr: "Échec de la confirmation de l'abonnement",
    es: 'Error al confirmar la suscripción',
    de: 'Abonnement konnte nicht bestätigt werden',
    zh: '无法确认订阅',
    hi: 'सदस्यता की पुष्टि करने में विफल',
    ar: 'فشل تأكيد الاشتراك',
    pt: 'Falha ao confirmar a assinatura',
    ru: 'Не удалось подтвердить подписку',
    ja: '登録の確認に失敗しました',
    cs: 'Odběr se nepodařilo potvrdit.',
    sk: 'Odber sa nepodarilo potvrdiť.',
    pl: 'Nie udało się potwierdzić subskrypcji'
  },
  unsubscribeSuccess: {
    en: 'You have been unsubscribed successfully.',
    fr: 'Vous avez été désabonné avec succès.',
    es: 'Se ha dado de baja correctamente.',
    de: 'Sie wurden erfolgreich abgemeldet.',
    zh: '您已成功取消订阅。',
    hi: 'आपकी सदस्यता सफलतापूर्वक समाप्त कर दी गई है।',
    ar: 'تم إلغاء اشتراكك بنجاح.',
    pt: 'Você foi cancelado com sucesso.',
    ru: 'Вы успешно отписаны.',
    ja: '正常に登録解除されました。',
    cs: 'Odběr byl zrušen.',
    sk: 'Odber bol zrušený.',
    pl: 'Zostałeś pomyślnie wypisany.'
  },
  unsubscribeFailed: {
    en: 'Failed to unsubscribe',
    fr: 'Échec du désabonnement',
    es: 'Error al darse de baja',
    de: 'Abmeldung fehlgeschlagen',
    zh: '取消订阅失败',
    hi: 'सदस्यता समाप्त करने में विफल',
    ar: 'فشل إلغاء الاشتراك',
    pt: 'Falha ao cancelar a assinatura',
    ru: 'Не удалось отписаться',
    ja: '登録解除に失敗しました',
    cs: 'Odběr se nepodařilo zrušit.',
    sk: 'Odber sa nepodarilo zrušiť.',
    pl: 'Nie udało się wypisać'
  }
}

export function getLanguage(): Language {
  // Get browser language
  const browserLang = navigator.language.split('-')[0].toLowerCase()

  // Check if browser language is supported
  const supportedLanguages: Language[] = [
    'en',
    'fr',
    'es',
    'de',
    'zh',
    'hi',
    'ar',
    'pt',
    'ru',
    'ja',
    'pl',
    'cs',
    'sk'
  ]

  if (supportedLanguages.includes(browserLang as Language)) {
    return browserLang as Language
  }

  // Default to English
  return 'en'
}

export function getTranslation(key: string, language: Language = getLanguage()): string {
  if (translations[key] && translations[key][language]) {
    return translations[key][language] as string
  }

  // Fallback to English
  if (translations[key] && translations[key]['en']) {
    return translations[key]['en'] as string
  }

  // Return key if no translation found
  return key
}
