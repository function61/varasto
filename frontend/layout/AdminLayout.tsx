import ArrowLeftRight from 'bootstrap-icons/icons/arrow-left-right.svg';
import BodyText from 'bootstrap-icons/icons/body-text.svg';
import Clock from 'bootstrap-icons/icons/clock.svg';
import CloudUploadFill from 'bootstrap-icons/icons/cloud-upload-fill.svg';
import GraphUp from 'bootstrap-icons/icons/graph-up.svg';
import HddFill from 'bootstrap-icons/icons/hdd-fill.svg';
import HddNetworkFill from 'bootstrap-icons/icons/hdd-network-fill.svg';
import PeopleFill from 'bootstrap-icons/icons/people-fill.svg';
import Plugin from 'bootstrap-icons/icons/plugin.svg';
import ShareFill from 'bootstrap-icons/icons/share-fill.svg';
import Speedometer from 'bootstrap-icons/icons/speedometer.svg';
import TagsFill from 'bootstrap-icons/icons/tags-fill.svg';
import { getCurrentLocation } from 'f61ui/browserutils';
import { Panel } from 'f61ui/component/bootstrap';
import { Breadcrumb } from 'f61ui/component/breadcrumbtrail';
import { NavLink, renderNavLink } from 'f61ui/component/navigation';
import * as r from 'generated/frontend_uiroutes';
import { AppDefaultLayout } from 'layout/appdefaultlayout';
import * as React from 'react';

interface AdminLayoutProps {
	title: string;
	breadcrumbs: Breadcrumb[];
	children: React.ReactNode;
}

export class AdminLayout extends React.Component<AdminLayoutProps, {}> {
	render() {
		const currLoc = getCurrentLocation();

		function mkLink(title: string, icon: React.ReactNode, url: string): NavLink {
			return {
				title,
				icon,
				url,
				active: url === currLoc,
			};
		}

		const settingsLinks: NavLink[] = [
			mkLink('Health & server info', <Speedometer />, r.serverInfoURL()),
			mkLink('Volumes & mounts', <HddFill />, r.volumesURL()),
			mkLink('Subsystems', <Plugin />, r.subsystemsURL()),
			mkLink('Scheduled jobs', <Clock />, r.scheduledJobsURL()),
			mkLink('Metadata backup', <CloudUploadFill />, r.metadataBackupURL({ view: '' })),
			mkLink('Users', <PeopleFill />, r.usersURL()),
			mkLink('Metrics', <GraphUp />, r.metricsURL()),
			mkLink('Logs', <BodyText />, r.logsURL()),
			mkLink('Servers', <HddNetworkFill />, r.nodesURL()),
			mkLink('Replication policies', <ArrowLeftRight />, r.replicationPoliciesURL()),
			mkLink('Content metadata', <TagsFill />, r.contentMetadataURL()),
			mkLink('FUSE server & network folders', <ShareFill />, r.fuseServerURL()),
		];

		return (
			<AppDefaultLayout
				title={this.props.title}
				breadcrumbs={[
					{
						url: r.serverInfoURL(),
						title: 'Admin',
					},
					...this.props.breadcrumbs,
				]}
				children={
					<div className="row">
						<div className="col-md-3">
							<Panel heading="Admin">
								<ul className="nav nav-pills flex-column">
									{settingsLinks.map(renderNavLink)}
								</ul>
							</Panel>
						</div>
						<div className="col-md-9">{this.props.children}</div>
					</div>
				}
			/>
		);
	}
}
