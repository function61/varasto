import BookHalf from 'bootstrap-icons/icons/book-half.svg';
import Download from 'bootstrap-icons/icons/download.svg';
import House from 'bootstrap-icons/icons/house.svg';
import { getCurrentLocation } from 'f61ui/browserutils';
import { Panel } from 'f61ui/component/bootstrap';
import { Breadcrumb } from 'f61ui/component/breadcrumbtrail';
import { NavLink, renderNavLink } from 'f61ui/component/navigation';
import * as r from 'generated/frontend_uiroutes';
import { AppDefaultLayout } from 'layout/appdefaultlayout';
import * as React from 'react';

interface HelpLayoutProps {
	title: string;
	breadcrumbs: Breadcrumb[];
	children: React.ReactNode;
}

export class HelpLayout extends React.Component<HelpLayoutProps, {}> {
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

		const helpDocs: NavLink[] = [
			mkLink('Getting started', <House />, r.gettingStartedURL({ section: 'welcome' })),
			mkLink('Download client app', <Download />, r.downloadClientAppURL()),
			mkLink('Documentation site', <BookHalf />, 'https://function61.com/varasto/docs/'),
		];

		return (
			<AppDefaultLayout
				title={this.props.title}
				breadcrumbs={this.props.breadcrumbs.concat({
					url: r.gettingStartedURL({ section: 'welcome' }),
					title: 'Help',
				})}
				children={
					<div className="row">
						<div className="col-md-3">
							<Panel heading="Help">
								<ul className="nav nav-pills flex-column">
									{helpDocs.map(renderNavLink)}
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
