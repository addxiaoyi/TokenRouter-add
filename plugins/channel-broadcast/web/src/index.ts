import { definePlugin } from "@tokenflux/tokenrouter-plugin-sdk";
import ChannelStatus from "./ChannelStatus.vue";
import "./style.css";

// index.ts registers the manifest's administrator status page with the plugin host.
// Host configuration supplies secrets and scheduling options, while the page
// provides image previews and explicitly confirmed manual delivery actions. The
// page entry remains separate from native host settings and never receives the bot token.
definePlugin({ pages: { admin: ChannelStatus } });
