import { GetCampaignQuery } from "@/gql/graphql";

/** A campaign, as the campaign page loads it. */
export type CampaignData = NonNullable<GetCampaignQuery["campaigns"]["byId"]>;
