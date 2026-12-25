import type { Messages } from "./id.ts";

const rules = new Intl.PluralRules("en");
const count = (n: number, one: string, other = `${one}s`) =>
  `${n} ${rules.select(n) === "one" ? one : other}`;

export const en: Messages = {
  app: {
    skip: "Skip to content", nav: "Main", events: "Events",
    cart: (n) => n > 0 ? `Cart (${n})` : "Cart",
    assistant: "Ask", tickets: "My tickets",
    login: "Sign in", logout: "Sign out", account: "Account", privacy: "Privacy",
    language: "Language", loading: "Loading...", retry: "Try again",
    footer: "Run by the HMIF Committee",
    update: "A new version of the app is ready.", reload: "Reload",
  },
  list: {
    title: "Upcoming events", search: "Search events",
    category: "Category", all: "All categories",
    found: (n) => count(n, "event"), none: "No matching events.",
  },
  event: {
    back: "All events", about: "About this event", info: "From the organizers",
    order: "Order tickets", types: "Ticket type", quantity: "Quantity",
    add: "Add to cart",
    limit: (max) => `At most ${max} tickets per order.`,
    closed: "Ticket sales have not opened yet.",
    left: (n) => n === 0 ? "sold out" : `${n} left`,
    changed: (name, left) => left === 0
      ? `${name} tickets have just sold out. Choose another type.`
      : `Only ${left} ${name} left. The quantity was adjusted.`,
    poster: (title) => `Poster for ${title}`,
  },
  assistant: {
    title: "Ask the assistant", question: "Question", send: "Ask",
    stop: "Stop", thinking: "The assistant is answering...",
    intro: "Ask about dates, prices, or practical information. For "
      + "example: any music this week that still has tickets?",
    privacy: "Answered by AI. Do not type personal data. Questions are "
      + "kept for 30 days to improve the assistant.",
    searching: { events: "Looking for events...",
      info: "Reading the organizers' notes..." },
    sources: "Sources:", notice: "AI answers can be wrong.",
    helpful: "Helpful", unhelpful: "Not helpful",
    fallback: "The assistant is unavailable. Here are plain search results.",
    nothing: "The assistant is unavailable, and plain search found nothing.",
    stopped: "Stopped.", cut: "The answer was cut short.",
    failed: "The answer was interrupted. Please ask again.",
    forget: "Delete conversation", forgotten: "Conversation deleted.",
  },
  price: {
    free: "Free", soldOut: "Sold out", from: (money) => `from ${money}`,
  },
  cart: {
    title: "Cart", empty: "Your cart is empty.", browse: "Browse events",
    remove: "Remove", removeItem: (name) => `Remove ${name}`,
    quantityOf: (name) => `Quantity of ${name}`,
    gone: "This ticket is no longer on sale.",
    newTotal: (money) => `The total is now ${money}.`,
    removed: (name, money) => `${name} removed. The total is now ${money}.`,
    total: "Total", next: "Continue to checkout",
  },
  checkout: {
    title: "Review your order", as: (name) => `Ordering as ${name}`,
    submit: "Order now", sending: "Ordering...", done: "Order placed",
    success: (n) => `${count(n, "order")} placed.`,
    partial: (n) => `${count(n, "order")} not placed yet.`,
    toTickets: "Pay and view tickets",
    queued: (n) => `You are number ${n} in the queue.`,
    queueHelp: "This page updates itself. If you close it, you keep your "
      + "place and the result appears in My tickets.",
  },
  login: {
    title: "Sign in", email: "Email", password: "Password",
    submit: "Sign in", wrong: "Wrong email or password.",
    required: "Required.",
  },
  account: {
    title: "Account", name: "Name", save: "Save name", saved: "Name saved.",
    newsletter: "Event news",
    newsletterAsk: "Email me the events of the next two weeks, at most "
      + "once a week.",
    newsletterHelp: "This does not affect buying tickets. You can turn it "
      + "off here or from any of the emails.",
    on: "Event news is on.", off: "Event news is off.",
    data: "Download my data",
    dataHelp: "One JSON file with everything we store about you.",
    download: "Download", downloaded: "Your data has been downloaded.",
    password: "Password", wrong: "Wrong password.",
    erase: "Delete account",
    eraseHelp: "Your name, email, orders, and questions are deleted right "
      + "away and cannot be brought back. Unpaid orders are cancelled.",
    eraseTickets: "Paid tickets stay valid, but only exist in your email. "
      + "Keep that email: we cannot send it again or tell you when the "
      + "event changes.",
    eraseConfirm: "Delete forever", keep: "Never mind",
    erased: "Account deleted",
    erasedText: "Your personal data has been deleted from TiketKampus. "
      + "Backup copies expire within 35 days. Keep this address in case "
      + "you still have questions.",
  },
  tickets: {
    title: "My tickets", empty: "No orders yet.", more: "Load more",
    cancel: "Cancel order", keep: "Keep it",
    confirm: (title) => `Cancel your order for ${title}?`,
    warning: "Your tickets are released and others can buy them.",
    cancelled: (title) => `Your order for ${title} was cancelled.`,
    codes: "E-ticket codes", pay: "Pay",
    payBefore: (time) => `Pay before ${time}.`,
    paid: (title) => `Your order for ${title} is paid. Tickets issued.`,
    count: (n, type) => count(n, `${type} ticket`),
  },
  deadline: {
    title: "Your time to pay is running out",
    text: (title, time) => `Your order for ${title} is released on ${time}.`,
    extend: "Add 10 minutes", pay: "Pay now", close: "Close",
    extended: (time) => `New deadline: ${time}.`,
  },
  saved: {
    notice: (name, time) => `The server cannot be reached. `
      + `This is a copy of ${name}'s tickets saved on ${time}.`,
  },
  reminders: {
    title: "Event reminders",
    off: "Get a notification one day before the event starts.",
    on: "Reminders are on for this device.",
    denied: "Notifications are blocked. Allow them in browser settings.",
    install: "On iPhone, add TiketKampus to your Home Screen first.",
    start: "Remind me", stop: "Turn off reminders",
  },
  gate: {
    title: "Entrance", open: "Open the entrance",
    back: "Back to the event page", name: "Entrance name", main: "Main",
    camera: "Camera picture", start: "Turn the camera on",
    stop: "Turn the camera off", ready: "Point the camera at the QR code.",
    noCamera: "The camera cannot be used. Allow it in the browser settings, "
      + "take a photo of the code, or type the code.",
    typed: "Code under the QR", check: "Check", photo: "Photo of the QR code",
    tally: "Number inside",
    inside: (n, issued) => `${n} of ${issued} have entered`,
    waiting: (n) => `${n} not yet sent to the server.`,
    sent: "Everything has been sent to the server.",
    updated: (time) => `Last data ${time}.`,
    offline: "No server. This phone still checks that tickets are genuine, "
      + "but cannot see who entered at other entrances.",
    saved: "This page can be opened without a network.",
    unsaved: "This page is not saved yet. Leave it open for a moment "
      + "while there is a network.",
    unsure: "Not yet compared with other entrances.",
    first: (gate, time) => `Used at ${gate}, ${time}.`,
    verdict: {
      welcome: "Come in", used: "Already used",
      revoked: "Cancelled", wrong_event: "Another event",
      forged: "Forged", unknown: "Unknown",
      unsigned: "Ask the server", not_ticket: "Not a ticket",
    },
  },
  status: {
    pending: "Awaiting payment", paid: "Paid",
    cancelled: "Cancelled", expired: "Expired",
  },
  missing: {
    title: "Page not found", failed: "Something went wrong",
    home: "Back to the event list",
  },
  errors: {
    network: "The server cannot be reached. Check your connection.",
    timeout: "The server took too long to answer.",
    "sold-out": "Not enough tickets left.",
    "person-limit": "At most four tickets of one type per person.",
    "owns-events": "This account owns events. Hand them over first.",
    "old-notice": "The privacy notice has changed. Read it, then try again.",
    "sales-closed": "Sales have closed.",
    "not-found": "Not found.",
    "not-cancellable": "This order can no longer be cancelled.",
    "not-payable": "This order is no longer awaiting payment.",
    "not-extendable": "The deadline cannot be extended again.",
    busy: "Many people are signing in. Wait a moment, then try again.",
    unavailable: "This service is not available right now.",
    unauthenticated: "Your session has ended. Please sign in again.",
    "rate-limited": "Too many attempts. Wait a moment.",
    "assistant-quota": "No questions left for today. Try tomorrow.",
    other: "Something went wrong. Please try again later.",
  },
};
