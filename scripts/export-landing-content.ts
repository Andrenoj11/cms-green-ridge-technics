// Exports the landing page's current content (lib/content.ts + messages/*.json)
// into the CMS seed format. Run from the landing page repository:
//
//   cd ../compro-green-ridge-technics
//   npx tsx --tsconfig tsconfig.json ../cms-green-ridge-technics/scripts/export-landing-content.ts \
//     > ../cms-green-ridge-technics/backend/internal/seed/content.json
import { company, profile, services, articles, careers, pageInfo, imageAlt, m } from "@/lib/content";

const entries: { collection: string; slug: string; data: Record<string, unknown> }[] = [];
const add = (collection: string, data: Record<string, unknown>, slug = "") => entries.push({ collection, slug, data });

add("company", { name: company.name, legalName: "PT Green Ridge Technics", email: company.email, phone: company.phone, address: company.address, serviceAreas: company.serviceAreas });
add("home", {
  heroImage: "/images/data-center.jpg",
  faq: [
    ["home.do_i_need_all_of_the_services", "home.not_necessarily_the_scope_can_be_tailored"],
    ["home.when_should_we_start_a_conversation", "home.as_soon_as_project_requirements_start_taking"],
    ["home.what_should_i_prepare_for_an_initial", "home.facility_type_location_service_requirements_and_an"],
    ["home.what_does_the_verification_process_deliver", "home.deliverables_match_the_agreed_service_such_as"],
  ].map(([q, a]) => ({ question: m(q as never), answer: m(a as never) })),
});
const { directorName, ...profileText } = profile;
add("profile", { image: "/images/profile-about.png", ...profileText, directorName });
for (const s of services) add("services", {
  number: s.number, icon: s.icon, name: s.name, heading: s.heading, tagline: s.tagline, description: s.description,
  seoDescription: m(`seo.${s.slug}.description` as never), image: s.image, scope: s.scope, deliverable: s.deliverable, guide: s.guide,
}, s.slug);
for (const a of articles) add("articles", { title: a.title, excerpt: a.excerpt, category: a.category, image: a.image, read: a.read, publishedAt: "", paragraphs: a.paragraphs }, a.slug);
add("careers", { applyUrl: careers.applyUrl, datePosted: careers.datePosted, validThrough: careers.validThrough });
for (const j of careers.jobs) add("jobs", { title: j.title, summary: j.summary, experience: j.experience, monthsOfExperience: j.monthsOfExperience, tags: j.tags, responsibilities: j.responsibilities, qualifications: j.qualifications, advantages: j.advantages }, j.slug);
for (const g of [
  { image: "/images/data-center.jpg", title: m("interactive.digital_infrastructure"), category: "facilities" },
  { image: "/images/engineering.jpg", title: m("interactive.focused_on_every_detail"), category: "engineering" },
  { image: "/images/building.jpg", title: m("interactive.a_wider_perspective"), category: "facilities" },
  { image: "/images/industrial.jpg", title: m("interactive.behind_system_performance"), category: "engineering" },
]) add("gallery", g);
for (const [icon, name, detail, examples] of [
  ["wind", "pages.airflow_measurement", "pages.instruments_for_measuring_air_velocity_and_volume", "ui.airflow_instruments"],
  ["gauge", "pages.pressure_measurement", "pages.pressure_and_differential_pressure_measurement_to_understand", "ui.pressure_instruments"],
  ["thermometer", "pages.thermal_measurement", "pages.temperature_and_humidity_monitoring_for_environmental_and", "ui.thermal_instruments"],
  ["zap", "pages.electrical_measurement", "pages.instrument_categories_for_assessing_electrical_parameters_within", "ui.electrical_instruments"],
  ["audio-lines", "pages.environmental_measurement", "pages.assessment_of_working_environments_and_equipment_response", "ui.environmental_instruments"],
  ["scan-line", "pages.documentation_tracking", "pages.structured_records_for_tracking_findings_follow_up", "ui.documentation_instruments"],
]) add("equipment", { icon, name: m(name as never), detail: m(detail as never), examples: m(examples as never) });

const pages: Record<string, unknown> = { home: { seoTitle: m("seo.home.title"), seoDescription: m("seo.home.description") } };
for (const [key, info] of Object.entries(pageInfo)) {
  if (key === "projects") continue;
  // The services hero shows the SEO heading, so store what visitors actually see.
  pages[key] = key === "services" ? { ...info, title: m("seo.services.title"), description: m("seo.home.description") } : info;
}
add("pages", pages);

console.log(JSON.stringify({ entries, mediaAlt: imageAlt }, null, 2));
