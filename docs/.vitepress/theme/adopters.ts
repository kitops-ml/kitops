export type Adopter = {
  /** Organization name, as it should be displayed. */
  name: string
  /**
   * Optional logo, as a URL path to a file in `src/public/images/adopters/`. Falls back to the name when absent.
   * The home page "Used by teams at" section shows every listed adopter that has a logo, so use an
   * all-white (#fff) monochrome logo with a transparent background.
   */
  logo?: string
  /** Rendered width/height of the logo, matching its intrinsic aspect ratio. */
  logoWidth?: number
  logoHeight?: number
  /** Link to the organization's site. */
  url?: string
}

export type CaseStudyAdopter = Adopter & {
  /** How the organization uses KitOps — a sentence or two. */
  usage: string
  /** Link to the published case study. Required — that is what puts them in this section. */
  caseStudyUrl: string
  /** Optional pull quote from someone at the organization. */
  quote?: {
    text: string
    /** A person's name, or a role when the source only attributes by role. */
    author: string
    title?: string
  }
}

/**
 * Adopters with a published case study. Rendered as cards with a
 * "Read the full case study" link.
 *
 * Logos go in `docs/src/public/images/adopters/`.
 */
export const caseStudyAdopters: CaseStudyAdopter[] = [
  {
    name: 'Arlequin AI',
    url: 'https://arlequin.ai',
    caseStudyUrl: 'https://jozu.com/arlequin-kitops-case-study/',
    usage: 'A topological deep learning research lab that standardized on ModelKits as its packaging and versioning standard — bundling the model card, MLflow experiment pointers, LakeFS dataset references, and configuration into a single OCI artifact it promotes from dev to staging to production.',
    quote: {
      text: 'It felt like discovering containerization. It feels like Docker for models.',
      author: 'Aymeric Alixe',
      title: 'MLOps/DevOps Engineer'
    }
  },
  {
    name: 'BDR',
    caseStudyUrl: 'https://jozu.com/case-study/',
    usage: 'An IT security provider delivering AI/ML projects for government agencies and security-conscious organizations, using ModelKits to package datasets and model milestones across its development lifecycle and to automate Kubernetes deployments.',
    quote: {
      text: 'We have MLflow, but executives need a tamper proof and auditable solution. We were considering customizing MLflow to add secure storage but now we don’t have to!',
      author: 'MLOps Tech Lead'
    }
  }
]

/**
 * Adopters without a case study. Rendered as a simple list.
 *
 * Only add organizations that have given permission to be listed.
 *
 * Example entry:
 *
 *   { name: 'Example Corp', url: 'https://example.com' }
 */
export const listedAdopters: Adopter[] = [
  { name: 'Oak Ridge National Laboratory', url: 'https://www.ornl.gov' },
  { name: 'Pacific Northwest National Laboratory', url: 'https://www.pnnl.gov' },
  { name: 'De Sammensluttede Vognmænd (DSV)', url: 'https://www.dsv.com' },
  { name: 'Jozu', url: 'https://jozu.com' },
  { name: 'NTT DATA', url: 'https://www.nttdata.com', logo: '/images/adopters/ntt-data.svg', logoWidth: 119, logoHeight: 26 },
  { name: 'KARL STORZ', url: 'https://www.karlstorz.com', logo: '/images/adopters/karl-storz.svg', logoWidth: 113, logoHeight: 40 },
  { name: 'mmmake', url: 'https://www.mmmake.com', logo: '/images/adopters/mmmake.svg', logoWidth: 96, logoHeight: 30 },
  { name: 'Henkel', url: 'https://www.henkel.com', logo: '/images/adopters/henkel.svg', logoWidth: 64, logoHeight: 36 },
  { name: 'PepsiCo', url: 'https://www.pepsico.com', logo: '/images/adopters/pepsico.svg', logoWidth: 122, logoHeight: 30 },
  { name: 'imec', url: 'https://www.imec-int.com', logo: '/images/adopters/imec.svg', logoWidth: 90, logoHeight: 28 },
  { name: 'Siemens', url: 'https://www.siemens.com', logo: '/images/adopters/siemens.svg', logoWidth: 110, logoHeight: 20 },
  { name: 'Convex', url: 'https://www.convex.com', logo: '/images/adopters/convex.svg', logoWidth: 95, logoHeight: 34 },
  { name: 'Clarivate', url: 'https://clarivate.com', logo: '/images/adopters/clarivate.svg', logoWidth: 134, logoHeight: 26 },
  { name: '4Tel', url: 'https://www.4tel.com.au', logo: '/images/adopters/4tel.png', logoWidth: 103, logoHeight: 34 },
  { name: 'Supermicro', url: 'https://www.supermicro.com', logo: '/images/adopters/supermicro.svg', logoWidth: 69, logoHeight: 36 },
  { name: 'Wiz', url: 'https://www.wiz.io', logo: '/images/adopters/wiz.svg', logoWidth: 60, logoHeight: 30 },
  { name: 'Neo4j', url: 'https://neo4j.com', logo: '/images/adopters/neo4j.svg', logoWidth: 101, logoHeight: 34 },
  { name: 'Johnson & Johnson', url: 'https://www.jnj.com', logo: '/images/adopters/johnson-and-johnson.svg', logoWidth: 132, logoHeight: 26 },
  { name: 'UKG', url: 'https://www.ukg.com', logo: '/images/adopters/ukg.svg', logoWidth: 74, logoHeight: 30 }
]
